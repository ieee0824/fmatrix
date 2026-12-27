"""Exact signed compact groups with equally spaced shared zeros."""
from argparse import ArgumentParser
from itertools import combinations

from armprobe.report import require
from row_match import FIXTURES
from row_compact import read
from row_states_arm import measure
from row_order import output
import row_hop_arm as hop
import row_twins_arm as ref
from zeroprobe.build_probe import method_names

ROOT = hop.ROOT.parent/"hinge"
NAMES = ("direct-or-csr","fast4","fast8","rot8","fast-tight","fast-pair","match",
         "room","fixed","fit","byte","join")


def numbers(r,name):
    return list(map(int,r[name].split()))


def records(offline,smoke):
    names = [*read(hop.ROOT/"cases.csv"),*(r for r in read(ref.ROOT/"cases.csv") if r["case"].startswith("twins-"))]
    previous = {r["case"]:r for r in read(ROOT/"cases.csv")} if offline else {}
    for x in names:
        case,m = x["case"],int(x["m"])
        if smoke and case not in ("tr-paint-sorted-257","hop-random-257","twins-adjacent-509",
                                   "strips-spike-509","strips-uniform-509"):
            continue
        if offline:
            row = previous[case]
        else:
            frame = (FIXTURES/(case+".pmm1")).read_bytes()
            row = ref.ref.inspect(case,"prior",frame,m)
            row["profile"] = x.get("band","twins")
            row["edge"] = ref.observed(row,frame)
            columns = [bytes(frame[64+g:64+128*m:128]) for g in range(128)]
            for width,key in ((8,"active"),(16,"adjacent")):
                q = [len(set(zip(*columns[g:g+width],strict=True))-{(0,)*width}) for g in range(0,128,width)]
                row[key] = " ".join(map(str,q))
        for a,b in (("active","sizes"),("adjacent","pair_sizes")):
            require(all(y-z in (0,1) for z,y in zip(numbers(row,a),numbers(row,b),strict=True)),"zero count")
        require(all(str(row[k])==x[k] for k in ("case","inputs","answer","m","k","nnz","minimum","maximum")),"identity")
        yield row


def optimum(sizes):
    # Remove each pair of endpoints. Find the minimum inner gap by
    # a feasibility test, matching each largest item to the largest
    # remaining partner it can take, rather than pairing the extremes.
    n = len(sizes)
    def feasible(items,limit):
        a = sorted(items)
        while a:
            x = a.pop()
            for i in range(len(a)-1,-1,-1):
                if a[i]+x<limit:
                    a.pop(i)
                    break
            else:
                return False
        return True
    def trial(i,j):
        items = [x for h,x in enumerate(sizes) if h!=i and h!=j]
        low,high = 0,511
        while high-low>1:
            mid = (high+low)//2
            if feasible(items,mid):
                high = mid
            else:
                low = mid
        return 1+sizes[i]+sizes[j]+(n//2-1)*high,high,i,j
    return min(trial(i,j) for i,j in combinations(range(n),2))


def plan(name,r):
    if name in NAMES[4:7]:
        v = ref.schedule(name,r)
        return {k:v[k] for k in ("case","method","groups","keys","pitch","words","gaps",
                                  "left_B","work_B","work_read_B","work_write_B")}
    m = int(r["m"])
    q = numbers(r,"active")
    if name=="join" and max(numbers(r,"adjacent"))<=255:
        q = numbers(r,"adjacent")
    n = len(q)
    require(n in (8,16) and min(q)>=0 and max(q)<256,"arm length")
    if name=="room":
        words,pitch = 4096,512
    elif name=="fixed":
        pitch = max(1+q[i]+q[i+1] for i in range(1,n-1,2))
        words = 1+q[0]+q[-1]+(n//2-1)*pitch
    else:
        words,pitch,_,_ = optimum(q)
    tables = (16//n)*sum(v>0 for v in q)
    keys = sum(q)+n//2
    mask_B = sum(q)*(16//n)
    require(keys<=words,"overlap")
    return dict(case=r["case"],method=name,groups=n,keys=keys,pitch=pitch,words=words,gaps=words-keys,
                left_B=8+2*n+mask_B+n*m,work_B=8*words+4096//n,
                work_read_B=8*(30*tables+2*mask_B+m*n),work_write_B=8*(32*tables+keys))


def shape(name,items):
    return ref.shape("fast8" if name=="rot8" else name,items)


def verify(jobs,counts,names=NAMES):
    require(len(counts)==2*len(jobs)*len(names),"counter count")
    for case,items in jobs.items():
        m = int(items[1]["m"])
        for name in names:
            left,work = shape(name,items)[:2]
            for phase in ("setup","full"):
                r = counts[case,phase,name]
                expected = dict(m=m,k=128,left_B=left,work_B=work,dst_read_B=0,dst_write_B=0)
                if phase=="full":
                    expected.update(allocated_B=0,dst_write_B=16*m)
                    if name in items[2]:
                        expected.update({k:items[2][name][k] for k in ("work_read_B","work_write_B")})
                    elif name!="direct-or-csr":
                        groups = 128//int(name[-1])
                        expected.update(work_read_B=work+8*groups*(m-1),work_write_B=work)
                else:
                    require(int(r["allocated_B"])>=left,"missing plan")
                require(int(r["insns"])>0,"empty interval")
                for k,v in expected.items():
                    require(int(r[k])==v,f"{case} {name} {phase} {k}: {r[k]} != {v}")


def main(args):
    require(not args.offline or args.check,"--offline needs --check")
    require(not (args.smoke and args.check),"smoke uses guest")
    require(tuple(method_names("hinge"))==NAMES,"guest methods")
    jobs = {r["case"]:(None,r,{name:plan(name,r) for name in NAMES[4:]}) for r in records(args.offline,args.smoke)}
    require(len(jobs)==(5 if args.smoke else 39),"cases")
    dest = ROOT/"arm/counts.csv"
    if args.offline:
        rows = read(dest)
        counts = {(r["case"],r["phase"],r["method"]):r for r in rows}
        require(len(rows)==len(counts),"duplicate counters")
    else:
        counts,_,_ = measure(jobs,methods=NAMES,replay=False,experiment="hinge",roster=NAMES,layout=shape)
    verify(jobs,counts)
    if not args.smoke:
        output(ROOT/"cases.csv",(r for _,r,_ in jobs.values()),args.check)
        output(ROOT/"plans.csv",(p for _,_,plans in jobs.values() for p in plans.values()),args.check)
        output(dest,counts.values(),args.check)
    print("checked",len(counts)//2,"products per direction")


if __name__=="__main__":
    cli = ArgumentParser(description=__doc__)
    for opt in ("--check","--offline","--smoke"):
        cli.add_argument(opt,action="store_true")
    main(cli.parse_args())
