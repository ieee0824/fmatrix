"""Compare overlapping nine-bit windows with four-at-a-time signed sums on ARM1176."""
from collections import Counter
from armprobe.report import require
from row_compact import read
from row_order import output
from row_states_arm import measure
from row_peel_arm import options
from row_paths_arm import contents
from turns_rival_bound import interval
from turns_rival_codec import signed
import row_turns_arm as turns

ROOT = turns.ROOT.parent/"overlap"
NAMES = ("dense","direct-or-csr","word4","word-rot","index","shared","signed","order","flip",
         "aligned","tuned","book","window","stagger","endpoint")
SMOKE = turns.SMOKE | {"corpus-mnist-0"}


def describe(r):
    words,_ = contents(r)
    kinds = set()
    calls = better = inverted = neg = newneg = 0
    total = free = sw = sg = split = tuned = 0
    for x in words:
        _,tokens = signed(x,128)
        initial,other = signed(x,128,True)
        f,g = len(tokens),len(other)
        inverted += initial
        # The first sign is positive. Each selector stores the next sign.
        n = sum(t>>7 for t in tokens[:-1])
        chosen = n
        if n%4 > f%4:
            calls += 1
            opt,lo,hi = interval(x,128)
            require(opt==f and lo<=n<=hi,"sign interval")
            chosen = min(range(lo,hi+1),key=lambda a:((a%4)+(f-a)%4,abs(a-n),a))
        better += chosen!=n
        kinds.add((f-chosen,chosen))
        neg += n
        newneg += chosen
        total += f
        free += g
        sw += 14+20*(f//4)+8*(f%4)
        sg += 14+20*(g//4)+8*(g%4)
        split += 19+19*(f//4)+7*(f%4)+9*(n%4>f%4)
        tuned += 19+19*(f//4)+7*(f%4)+9*(chosen%4>f%4)
    require(total==int(r["signed"]) and free==int(r["free"]),"shortest terms")
    return dict(r,negative=neg,tuned_negative=newneg,dp=calls,better=better,kinds=len(kinds),
                initial=inverted,scan_window=sw,scan_free=sg,scan_aligned=split,scan_tuned=tuned)


def jobs_for(smoke=False,offline=False,saved=False):
    rows = read(turns.ROOT/"cases.csv")
    require(Counter(r["band"] for r in rows)==turns.BANDS,"input bands")
    if smoke:
        rows = [r for r in rows if r["case"] in SMOKE]
        require(len(rows)==len(SMOKE),"smoke inventory")
    if offline or saved:
        old = read(ROOT/"cases.csv")
        for a,b in zip(old,rows,strict=True):
            require(all(a[k]==v for k,v in b.items()),"changed input")
            if saved:
                contents(a)
        rows = old
    else:
        rows = [describe(r) for r in rows]
    jobs = {r["case"]:(None,r,{}) for r in rows}
    require(len(jobs)==len(rows),"duplicate case")
    return jobs


def shape(name,items):
    if name in NAMES[:9]:
        return turns.shape(name,items)
    r = items[1]
    m = int(r["m"])
    d = int(r["kinds"])
    f = int(r["free" if name=="endpoint" else "signed"])
    if name in ("aligned","tuned","book"):
        size = 2*m+f
        if name=="book":
            size += 2+(2*d-m if d<=256 else 0)
        return size,2040,0,0,0
    return m+f,4096,0,0,0


def verify(jobs,counts):
    require(len(counts)==len(jobs)*len(NAMES)*2,"counter coverage")
    overhead = {a:set() for a in ("aligned","tuned","window","stagger","endpoint")}
    for c,items in jobs.items():
        r = items[1]
        m,f,g,d = (int(r[k]) for k in ("m","signed","free","kinds"))
        require(0<=g<=f<=64*m and 1<=d<=m and 0<=int(r["better"])<=int(r["dp"])<=m,"tail bounds")
        require(int(r["scan_aligned"])-int(r["scan_tuned"])==9*int(r["better"]),"tail cost")
        for name in NAMES:
            left,work = shape(name,items)[:2]
            for phase in ("setup","full"):
                t = counts[c,phase,name]
                expected = dict(m=m,k=128,left_B=left,work_B=work,dst_read_B=0,dst_write_B=0)
                if phase=="full":
                    expected.update(allocated_B=0,dst_write_B=16*m)
                    if name not in NAMES[:4]:
                        reads = {"index":0,"shared":int(r["terms"]),"flip":int(r["flip"])+int(r["inverted"]),
                                 "endpoint":g+int(r["initial"])}.get(name,f)
                        expected.update(work_write_B=work,work_read_B=8*reads)
                    if name in ("word4","word-rot"):
                        groups = 32 if name=="word4" else 16
                        expected.update(work_write_B=work,work_read_B=work+8*groups*(m-1))
                    if name in overhead:
                        model = {"stagger":"window","endpoint":"free"}.get(name,name)
                        cost = int(r["scan_"+model])+(4*m if name=="endpoint" else 0)
                        overhead[name].add(int(t["insns"])-cost)
                else:
                    require(int(t["allocated_B"])>=left,"missing plan")
                require(int(t["insns"])>0,"empty trace")
                for k,v in expected.items():
                    require(int(t[k])==v,f"{c} {name} {phase} {k} got {t[k]}, expected {v}")
    for name,extra in overhead.items():
        require(len(extra)==1 and min(extra)>0,f"{name} nonconstant overhead {sorted(extra)[:8]}")
    print("fixed instructions outside the scan",overhead)


def main(args):
    jobs = jobs_for(args.smoke,args.offline,args.saved)
    if not args.smoke:
        output(ROOT/"cases.csv",[r for _,r,_ in jobs.values()],args.check)
    if args.plan:
        return
    dest = ROOT/"arm/counts.csv"
    if args.offline:
        table = read(dest)
        counts = {(r["case"],r["phase"],r["method"]):r for r in table}
        require(len(counts)==len(table),"duplicate trace")
    else:
        counts,_,_ = measure(jobs,methods=NAMES,replay=False,experiment="overlap",roster=NAMES,layout=shape)
    verify(jobs,counts)
    if not args.smoke:
        output(dest,counts.values(),args.check)
    print("verified",len(counts)//2,"products in each direction")


if __name__=="__main__":
    main(options(__doc__,"overlap",NAMES))
