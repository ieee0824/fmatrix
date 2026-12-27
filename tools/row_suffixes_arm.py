"""Recount every feasible interval independently before running the ARM1176 products."""
from argparse import ArgumentParser
from array import array
from functools import reduce
from hashlib import sha256
from operator import or_
from random import Random

from armprobe.report import require
from row_compact import read
import row_corpus128_arm as corpus
from row_match import FIXTURES
from row_order import output
import row_pairtrap_arm as trap
from row_states_arm import measure
from row_strips_arm import binary_frame, placement
import row_trios_arm as trio
import row_widekeys as ref
import row_widekeys_arm as wide
from zeroprobe.build_probe import method_names

ROOT = trap.ROOT.parent/"suffixes"
NAMES = ("direct-or-csr","fast4","rot8","active3","gain","guard","edge8","edge1","live","long")
LENGTHS = (1021,4093,12289)
SMOKE = ("corpus-uci-chess",trap.TRAP[-1],trap.REVERSE[0],"suffixes-local-1021","suffixes-plane-1021")


def artificial(m,layout):
    rng = Random(202612281200+m)
    left = bytearray(128*m)
    for i in range(m):
        for j in range(10):
            left[i*128+3*j+rng.randrange(3)] = 1
    rhs = array("b",[-128,127]+[rng.randrange(-128,128) for _ in range(510)])
    if layout=="plane":
        order = [3*j+v for v in range(3) for j in range(10)]+list(range(30,128))
        rhs = array("b",(x for i in order for x in rhs[4*i:4*i+4]))
        old = left[:]
        for j,i in enumerate(order[:30]):
            left[j::128] = old[i::128]
    return bytes(binary_frame(m,left,rhs))


def raw_words(r,data):
    m = int(r["m"])
    require(sha256(data[64:64+m*128+512]).hexdigest()==r["inputs"],"input digest")
    require(sha256(data[64+m*128+512:64+m*144+512]).hexdigest()==r["answer"],"answer digest")
    return [int.from_bytes(bytes(trio.REVERSE[data[j:j+8]] for j in range(i,i+128,8)),"little")
            for i in range(64,64+m*128,128)]


def examples(smoke,offline):
    saved = {r["case"]:r for r in read(trap.ROOT/"cases.csv")}
    plans = {(p["case"],p["method"]):p for p in read(trap.ROOT/"plans.csv")}
    for key,r in saved.items():
        if smoke and key not in SMOKE:
            continue
        words = None if offline else raw_words(r,(FIXTURES/(key+".pmm1")).read_bytes())
        yield r,words,{k:wide.schedule(r,k,plans[key,k]) for k in NAMES[3:6]}
    for m in LENGTHS:
        if smoke and m!=LENGTHS[0]:
            continue
        answers = set()
        for layout in ("local","plane"):
            key = f"suffixes-{layout}-{m}"
            data = artificial(m,layout)
            if not offline:
                dst = FIXTURES/(key+".pmm1")
                if not dst.exists():
                    dst.write_bytes(data)
                require(dst.read_bytes()==data,"changed synthetic fixture")
            r = {k:v for k,v in trio.measure_case(key,layout,data,m,128).items() if k in next(iter(saved.values()))}
            words = raw_words(r,data)
            masks = [sum(255<<(8*i) for i in ref.bits(part)) for part in range(16)]
            q = {j:len({x&mask for x in words}) for j,mask in enumerate(masks) if j}
            r["active"] = " ".join(map(str,[len({x>>(8*j)&255 for x in words}-{0}) for j in range(16)]))
            keep = corpus.ids(r)
            require(keep==list(range(4)) and r["minimum"]==r["maximum"]==10,"synthetic shape")
            answers.add(r["answer"])
            p = {"active3":dict(ref.solve(keep,m,{j:v for j,v in q.items() if v<=256},3,"ops"),m=m,n=4)}
            for k in ("gain","guard"):
                p[k] = dict(trap.describe(keep,m,trap.choose(4,m,k,q.__getitem__),q.__getitem__),m=m,n=4)
            yield {j:r[j] for j in next(iter(saved.values()))},words,{k:wide.schedule(r,k,p[k]) for k in NAMES[3:6]}
        require(len(answers)==1,"permutation changed product")


def projections(words,ids):
    # Exact projection by original-coordinate masks. No colex sorting,
    # rank compression, gap statistic, or reuse of neighbouring starts.
    for i in range(len(ids)):
        mask = 0
        row = []
        for j in ids[i:]:
            mask |= 1<<j
            seen = set()
            for x in words:
                seen.add(x&mask)
                if len(seen)>256:
                    break
            if len(seen)>256:
                break
            row.append(len(seen))
        yield row


def intervals(r,words,which,saved):
    key = r["case"]
    if words is not None:
        ids = list(ref.bits(reduce(or_,words))) if which=="live" else [8*g+b for g in corpus.ids(r) for b in range(8)]
        rows = list(projections(set(words),ids))
        rec = dict(case=key,source=which,ids=" ".join(map(str,ids)),
                   support="|".join(" ".join(map(str,x)) for x in rows))
    else:
        rec = saved[key,which]
        ids = list(map(int,rec["ids"].split()))
        rows = [list(map(int,x.split())) for x in rec["support"].split("|")]
    require(ids==sorted(set(ids)) and 1<=len(ids)<=128 and 0<=ids[0]<=ids[-1]<128,"columns")
    if which=="edge":
        require(ids==[8*g+b for g in corpus.ids(r) for b in range(8)],"active byte ids")
    require(len(rows)==len(ids),"support triangle")
    for i,row in enumerate(rows):
        require(min(8,len(ids)-i)<=len(row)<=len(ids)-i,"endpoint")
        for w,x in enumerate(row):
            prev = row[w-1] if w else 1
            suffix = rows[i+1][w-1] if w else 1
            require(max(prev,suffix)<=x<=min(2*prev,2*suffix,256,int(r["m"])),"projection bounds")
        require(len(row)==len(ids)-i or row[-1]>128,"premature cutoff")
    return rec,rows


def solve(rows,step,longest=False):
    n = len(rows)
    # Start at the right and solve for suffixes. A smaller unsigned
    # cut mask implements longer final intervals, including recursive ties.
    dp = {n:(0,0,0)}
    for i in reversed(range(0,n,step)):
        options = []
        for w in range(step,len(rows[i])+1,step):
            count,cost,mask = dp[i+w]
            q = rows[i][w-1]
            options.append((1+count,cost+(12*((w+7)//8)+1)*q,mask|(1<<i)))
        dp[i] = min(options)
    count,fee,mask = dp[0]
    if longest:
        end,mask,fee = n,0,0
        while end:
            i = next(i for i in range(end) if len(rows[i])>=end-i)
            mask |= 1<<i
            fee += (12*((end-i+7)//8)+1)*rows[i][end-i-1]
            end = i
        require(fee>=dp[0][1],"greedy below optimum")
    cuts = list(ref.bits(mask))+[n]
    require(len(cuts)==count+1 and cuts[0]==0 and all(i%step==0 for i in cuts),"interval count")
    widths = [b-a for a,b in zip(cuts,cuts[1:])]
    sizes = [rows[i][w-1] for i,w in zip(cuts,widths)]
    return widths,sizes,fee


def schedule(r,name,widths,sizes,fee):
    n,m,ng = sum(widths),int(r["m"]),len(sizes)
    lengths = [(w+7)//8 for w in widths]
    keys = sum(sizes)
    masks = sum(y*x for x,y in zip(lengths,sizes,strict=True))
    require(fee==12*masks+keys and ng<=16,"fee")
    words,pitch,_ = placement(sizes,"weave")
    plan = dict(case=r["case"],method=name,m=m,n=n,parts=ng,fee=fee,
                widths=" ".join(map(str,widths)),sizes=" ".join(map(str,sizes)))
    s = sum(lengths)
    work = dict(case=r["case"],method=name,groups=ng,keys=keys,words=words,pitch=pitch,
                left_B=5+4*ng+8*s+masks+ng*m,work_B=8*words+256*max(lengths),
                work_read_B=8*(30*s+2*masks+ng*m),work_write_B=8*(32*s+keys))
    return plan,work


def main(args):
    require(not args.offline or args.check,"--offline needs --check")
    require(not (args.smoke and (args.check or args.plan)),"smoke uses guest")
    require(tuple(method_names("suffixes"))==NAMES,"guest order")
    if not args.offline:
        FIXTURES.mkdir(exist_ok=True,parents=True)
    saved = {(r["case"],r["source"]):r for r in read(ROOT/"support.csv")} if args.offline else {}
    cases,records,plans,jobs = [],[],[],{}
    for r,words,work in examples(args.smoke,args.offline):
        cases.append(r)
        for source,labels in (("edge",NAMES[6:8]),("live",NAMES[8:])):
            rec,rows = intervals(r,words,source,saved)
            records.append(rec)
            for k in labels:
                plan,work[k] = schedule(r,k,*solve(rows,8 if k=="edge8" else 1,k=="long"))
                plans.append(plan)
        require(work["live"]["groups"]==work["long"]["groups"]==work["edge1"]["groups"]
                <=work["edge8"]["groups"],"bad interval count")
        jobs[r["case"]] = None,r,work
    require(len(jobs)==(len(SMOKE) if args.smoke else 30),"case count")
    if not args.smoke:
        for k,items in (("cases",cases),("support",records),("plans",plans)):
            output(ROOT/(k+".csv"),items,args.check)
    print("checked",len(plans),"interval plans",flush=True)
    if args.plan:
        return
    dest = ROOT/"arm/counts.csv"
    if args.offline:
        raw = read(dest)
        counts = {(r["case"],r["phase"],r["method"]):r for r in raw}
        require(len(counts)==len(raw),"duplicate interval")
    else:
        counts,_,_ = measure(jobs,methods=NAMES,replay=False,experiment="suffixes",roster=NAMES,
                             layout=corpus.signed.shape)
    wide.verify(jobs,counts,NAMES)
    if not args.smoke:
        output(dest.with_name("work.csv"),(p for _,_,w in jobs.values() for p in w.values()),args.check)
        output(dest,counts.values(),args.check)
    print("checked",len(counts)//2,"ARM products per direction")


if __name__=="__main__":
    cli = ArgumentParser(description=__doc__)
    for opt in ("--check","--smoke","--offline","--plan"):
        cli.add_argument(opt,action="store_true")
    main(cli.parse_args())
