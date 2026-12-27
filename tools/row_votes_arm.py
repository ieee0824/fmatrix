"""Count conditional exceptions by direct row sets and check the ARM1176 repair stream."""
from argparse import ArgumentParser
from array import array
from functools import cache
from hashlib import sha256
from random import Random

from armprobe.report import require
from row_compact import read
import row_corpus128_arm as corpus
from row_match import FIXTURES
from row_order import output
import row_pairtrap_arm as trap
from row_states_arm import measure
from row_strips_arm import binary_frame,placement
import row_suffixes_arm as sf
import row_trios_arm as trio
import row_widekeys as ref
import row_widekeys_arm as wide
from zeroprobe.build_probe import method_names

ROOT = sf.ROOT.parent/"votes"
NAMES = ("direct-or-csr","fast4","rot8","active3","guard","live","price","single","flat4",
         "right4","left4","both4","lower","upper")
MODES = NAMES[6:]
SMOKE = ("corpus-uci-connect","corpus-mnist-6","votes-after-1-1021","votes-before-1-1021")
PENALTY = dict(lower=12,upper=48)


def synthetic(m,a,direction):
    rng = Random(202612281400+m)
    data = bytearray()
    for _ in range(m):
        for _ in range(10):
            x = rng.randrange(256)
            data.extend((x>>i)&1 for i in range(8))
            data.extend(((x&mask).bit_count()&1)^(rng.randrange(256)<a)
                        for mask in (0x31,0x5a,0xc6,0xf3))
        data.extend(bytes(8))
    rhs = array("b",[-128,127]+[rng.randrange(-128,128) for _ in range(510)])
    if direction=="before":
        order = [(i//12)*12+(i+8)%12 for i in range(120)]+list(range(120,128))
        rhs = array("b",(v for i in order for v in rhs[4*i:4*i+4]))
        old = data[:]
        for j,i in enumerate(order):
            data[j::128] = old[i::128]
    return bytes(binary_frame(m,data,rhs))


def new_cases(smoke):
    fields = tuple(read(sf.ROOT/"cases.csv")[0])
    for m in (1021,12289):
        for a in (1,8,32):
            answers = set()
            if smoke and (m,a)!=(1021,1):
                continue
            for direction in ("after","before"):
                name = f"votes-{direction}-{a}-{m}"
                data = synthetic(m,a,direction)
                path = FIXTURES/(name+".pmm1")
                if not path.exists():
                    path.write_bytes(data)
                require(path.read_bytes()==data,"changed "+name)
                r = trio.measure_case(name,direction,data,m,128)
                words = sf.raw_words(r,data)
                r["active"] = " ".join(str(len({(x>>(8*j))&255 for x in words}-{0})) for j in range(16))
                answers.add(r["answer"])
                yield {k:r[k] for k in fields}
            require(len(answers)==1,"block permutation")


def sets(r):
    m = int(r["m"])
    frame = (FIXTURES/(r["case"]+".pmm1")).read_bytes()
    require(sha256(frame[64:64+m*128+512]).hexdigest()==r["inputs"],"source")
    require(sha256(frame[64+m*128+512:64+m*144+512]).hexdigest()==r["answer"],"answer")
    data = frame[64:64+m*128]
    table = bytes.maketrans(bytes([0,1]),b"01")
    cols = [int(data[i::128].translate(table),2) for i in range(128)]
    require(sum(x.bit_count() for x in cols)==int(r["nnz"]),"ones")
    return [v for v in cols if v]


def minorities(groups,column):
    pos = neg = 0
    for rowset,total in groups:
        u = (rowset&column).bit_count()
        if 2*u>total:
            neg += total-u
        else:
            pos += u
    return pos,neg


def oracle(cols,m):
    # Split exact row sets from each start. This neither sorts suffixes
    # nor coarsens classes. Count every tail's two signs separately.
    allrows = (1<<m)-1
    flat = [minorities([(allrows,m)],v) for v in cols]
    records = []
    qrows = []
    for i in range(len(cols)):
        groups = [allrows]
        qrows.append([])
        for j in range(i,len(cols)):
            updated = []
            for g in groups:
                one = g&cols[j]
                if one:
                    updated.append(one)
                if g!=one:
                    updated.append(g^one)
            if len(updated)>256:
                break
            groups = updated
            q = len(groups)
            qrows[-1].append(q)
            records.append((i,j+1,0,q,0,0,0,0))
            sizes = [(v,v.bit_count()) for v in groups if v&(v-1)]
            for direction,room in ((1,len(cols)-j-1),(-1,i)):
                add = sub = flat_add = flat_sub = 0
                for d in range(1,min(4,room)+1):
                    pos = j+d if direction>0 else i-d
                    x,y = minorities(sizes,cols[pos])
                    add += x
                    sub += y
                    flat_add += flat[pos][0]
                    flat_sub += flat[pos][1]
                    a,b = (i,j+1+d) if direction>0 else (i-d,j+1)
                    records.append((a,b,direction*d,q,add,sub,flat_add,flat_sub))
    return records,qrows


def best_edges(records,m,mode):
    penalty = PENALTY.get(mode,24)
    edges = {}
    for i,j,d,q,add,sub,flat_add,flat_sub in records:
        if ((mode=="price" and d) or (mode=="single" and d not in (0,1))
                or (mode in ("flat4","right4") and d<0) or (mode=="left4" and d>0)):
            continue
        if mode=="flat4":
            add,sub = flat_add,flat_sub
        cost = 6*m+(12*((j-i+7)//8)+1)*q+penalty*(add+sub)
        edge = (cost,abs(d),-d,q,add,sub)
        if (i,j) not in edges or edge<edges[i,j]:
            edges[i,j] = edge
    return edges


def solve(name,mode,edges,m,n):
    # Suffix recursion. For a fixed number of tables the smallest
    # integer boundary mask prefers a longer final differing interval.
    ends = [[] for _ in range(n)]
    for i,j in edges:
        ends[i].append(j)
    @cache
    def visit(i,budget):
        if i==n:
            return 0,0,0
        if not budget:
            return None
        options = []
        for j in ends[i]:
            suffix = visit(j,budget-1)
            if suffix is not None:
                value,count,mask = suffix
                options.append((edges[i,j][0]+value,count+1,mask|1<<i))
        return min(options,default=None)
    fee,count,mask = visit(0,16)
    visit.cache_clear()
    cuts = [*ref.bits(mask),n]
    parts = [edges[i,j] for i,j in zip(cuts,cuts[1:])]
    require(len(parts)==count and sum(p[0] for p in parts)==fee,"cost")
    fmt = lambda seq:" ".join(map(str,seq))
    return dict(case=name,method=mode,m=m,n=n,groups=count,fee=fee,
                widths=fmt(j-i for i,j in zip(cuts,cuts[1:])),tails=fmt(-p[2] for p in parts),
                sizes=fmt(p[3] for p in parts),adds=fmt(p[4] for p in parts),subs=fmt(p[5] for p in parts))


def details(p):
    m,n,ng = (int(p[k]) for k in ("m","n","groups"))
    widths,tails,sizes,adds,subs = (list(map(int,p[k].split())) for k in ("widths","tails","sizes","adds","subs"))
    require(sum(widths)==n and 1<=ng<=16 and all(len(x)==ng for x in (widths,tails,sizes,adds,subs)),"shape")
    lengths = [(w+7)//8 for w in widths]
    for w,t,q,x,y in zip(widths,tails,sizes,adds,subs,strict=True):
        require(0<=abs(t)<w and abs(t)<=4 and 1<=q<=min(m,256,1<<(w-abs(t))) and
                min(x,y)>=0 and x+y<=(m//2)*abs(t),"invalid core")
    keys = sum(sizes)
    masks = sum(x*y for x,y in zip(lengths,sizes,strict=True))
    errors = sum(adds)+sum(subs)
    require(int(p["fee"])==6*m*ng+12*masks+keys+PENALTY.get(p["method"],24)*errors,"wrong fee")
    s = sum(lengths)
    words,pitch,_ = placement(sizes,"weave")
    return dict(case=p["case"],method=p["method"],groups=ng,keys=keys,words=words,pitch=pitch,
                left_B=5+4*ng+8*s+masks+ng*m+4*(errors+bool(errors)),work_B=8*words+256*max(lengths),
                work_read_B=8*(30*s+2*masks+ng*m),work_write_B=8*(32*s+keys),
                positive=sum(adds),negative=sum(subs))


def controls(r,qrows):
    name,m = r["case"],int(r["m"])
    keep = corpus.ids(r)
    q,_ = ref.projections(r)
    lookup = lambda s:q.get(s,257)
    base = dict(ref.solve(keep,m,q,3,"ops"),m=m,n=len(keep))
    guard = dict(trap.describe(keep,m,trap.choose(len(keep),m,"guard",lookup),lookup),m=m,n=len(keep))
    return {"active3":wide.schedule(r,"active3",base),"guard":wide.schedule(r,"guard",guard),
            "live":sf.schedule(r,"live",*sf.solve(qrows,1))[1]}


def original(rows):
    old = {(p["case"],p["method"]):p for p in read(sf.ROOT/"arm/work.csv")}
    cases,plans,work = [],[],[]
    for r in rows:
        c,m = r["case"],int(r["m"])
        cases.append(r)
        cols = sets(r)
        records,qrows = oracle(cols,m)
        if (c,"live") in old:
            by_name = {k:old[c,k] for k in NAMES[3:6]}
            live = sf.schedule(r,"live",*sf.solve(qrows,1))[1]
            require(all(str(v)==by_name["live"][k] for k,v in live.items()),"live mismatch "+c)
        else:
            by_name = controls(r,qrows)
        for k in NAMES[3:6]:
            work.append(dict(by_name[k],positive=0,negative=0))
        for k in MODES:
            p = solve(c,k,best_edges(records,m,k),m,len(cols))
            plans.append(p)
            work.append(details(p))
        print(c,len(records),plans[-3]["groups"],flush=True)
    return cases,plans,work


def jobs_for(rows,plans,work):
    jobs = {}
    items = {(p["case"],p["method"]):p for p in work}
    expected = {(p["case"],p["method"]):p for p in plans}
    require(len(plans)==len(expected)==8*len(rows) and len(work)==len(items)==11*len(rows),"count")
    for r in rows:
        c = r["case"]
        by_name = {}
        for name in NAMES[3:]:
            x = items[c,name]
            if name in MODES:
                p = expected[c,name]
                require(all(str(v)==str(x[k]) for k,v in details(p).items()),"layout")
            by_name[name] = {k:int(v) if k not in ("case","method") else v for k,v in x.items()}
        fee = lambda k:int(expected[c,k]["fee"])
        errors = lambda k:by_name[k]["positive"]+by_name[k]["negative"]
        require(fee("both4")<=min(fee("left4"),fee("right4")) and
                fee("right4")<=min(fee("single"),fee("flat4")) and
                max(fee("flat4"),fee("single"))<=fee("price"),"containment")
        require(errors("lower")>=errors("both4")>=errors("upper"),"price slope")
        jobs[c] = None,r,by_name
    return jobs


def verify(jobs,counts,names=NAMES):
    require(len(counts)==len(jobs)*2*len(names),"incomplete ARM counts")
    for case,items in jobs.items():
        m = int(items[1]["m"])
        for name in names:
            left,work = corpus.signed.shape(name,items)[:2]
            for phase in ("setup","full"):
                x = counts[case,phase,name]
                expected = dict(m=m,k=128,left_B=left,work_B=work,dst_read_B=0,dst_write_B=0)
                if phase=="full":
                    expected.update(allocated_B=0,dst_write_B=16*m)
                    if name in items[2]:
                        detail = items[2][name]
                        extra = 16*(detail["positive"]+detail["negative"])
                        expected.update(dst_read_B=extra,dst_write_B=16*m+extra,
                                       work_read_B=detail["work_read_B"],work_write_B=detail["work_write_B"])
                    elif name in ("fast4","rot8"):
                        expected.update(work_read_B=work+8*(128//int(name[-1]))*(m-1),work_write_B=work)
                else:
                    require(int(x["allocated_B"])>=left,"missing plan")
                require(int(x["insns"])>0,"zero instructions")
                for k,v in expected.items():
                    require(int(x[k])==v,f"{case} {phase} {name} {k}: {x[k]} != {v}")


def main(args):
    require(not args.offline or args.check,"--offline needs --check")
    require(not args.smoke or not (args.check or args.plan or args.saved),"smoke uses the guest")
    require(not args.saved or not (args.offline or args.plan),"--saved uses local fixtures")
    require(tuple(method_names("votes"))==NAMES,"guest order")
    names = ("cases","plans","arm/work")
    if args.offline or args.saved:
        bundle = [read(ROOT/(k+".csv")) for k in names]
        legacy = read(sf.ROOT/"cases.csv")
        require(bundle[0][:len(legacy)]==legacy,"changed originals")
        if args.saved:
            for r in bundle[0]:
                sets(r)
    else:
        rows = [r for r in read(sf.ROOT/"cases.csv") if not args.smoke or r["case"] in SMOKE]
        bundle = original(rows+list(new_cases(args.smoke)))
    jobs = jobs_for(*bundle)
    require(len(jobs)==(len(SMOKE) if args.smoke else 42),"missing case")
    print("checked",len(bundle[1]),"plans",flush=True)
    if not (args.smoke or args.saved):
        for k,rows in zip(names,bundle,strict=True):
            output(ROOT/(k+".csv"),rows,args.check)
    if args.plan:
        return
    dest = ROOT/"arm/counts.csv"
    if args.offline:
        raw = read(dest)
        counts = {(r["case"],r["phase"],r["method"]):r for r in raw}
        require(len(counts)==len(raw),"duplicate interval")
    else:
        counts,_,_ = measure(jobs,methods=NAMES,replay=False,experiment="votes",roster=NAMES,
                             layout=corpus.signed.shape)
    verify(jobs,counts)
    if not args.smoke:
        output(dest,counts.values(),args.check)
    print("checked",len(counts)//2,"ARM products per direction")


if __name__=="__main__":
    cli = ArgumentParser(description=__doc__)
    for opt in ("--check","--smoke","--offline","--plan","--saved"):
        cli.add_argument(opt,action="store_true")
    main(cli.parse_args())
