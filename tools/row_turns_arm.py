"""Shortest signed prefix sums and two one-byte row headers on ARM1176."""
from array import array
from collections import Counter
from random import Random
import re

from armprobe.report import require
from row_compact import read
from row_order import output
from row_states_arm import measure
from row_peel_arm import options
from row_anchor_arm import materialize
from row_paths_arm import contents
import row_alternating_arm as alt

ROOT = alt.ROOT.parent/"turns"
NAMES = ("dense","direct-or-csr","word4","word-rot","index","split","shared","signed","order","plain","flip")
BANDS = dict(alt.BANDS,dots=3,holes=3,mixed=3,reverse=3)
SMOKE = {"corpus-uci-tic","corpus-mnist-6","turns-holes-509","turns-mixed-509"}
MASK = (1<<128)-1


def synth(m):
    rng = Random(202612282300+m)
    dots = [sum(1<<(8*j+rng.randrange(2,6)) for j in range(16)) for _ in range(m)]
    rng = Random(202612282400+m)
    b = array("b",[-128,127]+[rng.randrange(-128,128) for _ in range(510)])
    for band,mask in (("dots",0),("holes",MASK),("mixed",(1<<64)-1),("reverse",MASK^((1<<64)-1))):
        words = [v^mask for v in dots]
        yield materialize(f"turns-{band}-{m}",band,words,b),words


def minimum(d):
    return sum((len(x[0])+1)//2 for x in re.finditer("1+",bin(d)))


def describe(r,words):
    signed = free = flip = inverted = largest = 0
    for x in words:
        d = x^(x>>1)
        f,g = minimum(d),minimum(d&((1<<127)-1))
        c,q = alt.counts_for(x)[1],alt.counts_for(x^MASK)[1]
        h = min(c,q)
        require(f<=c and g<=h and 2*h<=3*g and max(f,h)<=64,"bound")
        signed += f
        free += g
        flip += h
        inverted += q<c
        largest = max(largest,f)
    return dict(alt.describe(r,words),signed=signed,free=free,flip=flip,inverted=inverted,max_signed=largest)


def cases(smoke,offline):
    if offline:
        yield from read(ROOT/"cases.csv")
        return
    for r in read(alt.ROOT/"cases.csv"):
        if not smoke or r["case"] in SMOKE:
            yield describe(r,contents(r)[0])
    for m in (alt.SIZES[:1] if smoke else alt.SIZES):
        for r,words in synth(m):
            if not smoke or r["case"] in SMOKE:
                yield describe(r,words)


def shape(name,items):
    r = items[1]
    m = int(r["m"])
    if name in alt.NAMES:
        return alt.shape(name,items)
    terms = {"signed":"signed","order":"signed","plain":"terms","flip":"flip"}[name]
    size = (1+(name=="signed"))*m+int(r[terms])
    work = {"signed":255,"order":512,"plain":380,"flip":380}[name]
    return size,8*work,0,0,0


def verify(jobs,counts):
    require(len(counts)==len(jobs)*len(NAMES)*2,"counter coverage")
    for c,items in jobs.items():
        row = items[1]
        m = int(row["m"])
        f,g,h,n = (int(row[key]) for key in ("signed","free","flip","terms"))
        require(0<=g<=f<=n and g<=h<=n and 2*h<=3*g and int(row["max_signed"])<=64,"bound")
        for name in NAMES:
            left,work = shape(name,items)[:2]
            for phase in ("setup","full"):
                r = counts[c,phase,name]
                expected = dict(m=m,k=128,left_B=left,work_B=work,dst_read_B=0,dst_write_B=0)
                if phase=="full":
                    expected.update(allocated_B=0,dst_write_B=16*m)
                    if name not in NAMES[:4]:
                        terms = left-m*(1+(name in ("split","signed")))
                        if name=="flip":
                            terms += int(row["inverted"])
                        expected.update(work_write_B=work,work_read_B=0 if name=="index" else 8*terms)
                    if name in ("word4","word-rot"):
                        groups = 32 if name=="word4" else 16
                        expected.update(work_write_B=work,work_read_B=work+8*groups*(m-1))
                else:
                    require(int(r["allocated_B"])>=left,"missing plan")
                require(int(r["insns"])>0,"empty trace")
                for k,v in expected.items():
                    require(int(r[k])==v,f"{c} {name} {phase} {k}: got {r[k]}, expected {v}")


def main(args):
    rows = list(cases(args.smoke,args.offline))
    jobs = {r["case"]:(None,r,{}) for r in rows}
    require(len(jobs)==len(rows),"duplicate case")
    if args.smoke:
        require(set(jobs)==SMOKE,"smoke cases")
    else:
        require(Counter(r["band"] for r in rows)==BANDS,"bands")
        for a,b in zip(read(alt.ROOT/"cases.csv"),rows):
            require(all(v==str(b[k]) for k,v in a.items()),"base input")
        for m in alt.SIZES:
            r = {v["band"]:v for v in rows if int(v["m"])==m}
            for a,b in (("dots","holes"),("mixed","reverse")):
                require(int(r[a]["nnz"])+int(r[b]["nnz"])==128*m and r[a]["flip"]==r[b]["flip"]
                        and r[a]["free"]==r[b]["free"],"complement")
        output(ROOT/"cases.csv",rows,args.check)
    if args.plan:
        return
    dest = ROOT/"arm/counts.csv"
    if args.offline:
        table = read(dest)
        counts = {(r["case"],r["phase"],r["method"]):r for r in table}
        require(len(counts)==len(table),"duplicate trace")
    else:
        counts,_,_ = measure(jobs,methods=NAMES,replay=False,experiment="turns",roster=NAMES,layout=shape)
    verify(jobs,counts)
    if not args.smoke:
        output(dest,counts.values(),args.check)
    print("checked",len(counts)//2,"products per direction and exact signed table traffic")


if __name__=="__main__":
    main(options(__doc__,"turns",NAMES))
