"""Post-trace A32 accounting for the six scan kernels, not a timing fit."""
from argparse import ArgumentParser
import re

from armprobe.report import require
from row_alternating_arm import ROOT, NAMES, read, output, contents

MODES = NAMES[4:]


def counts(row):
    d = row.bit_count()
    runs = list(re.finditer("1+",format(row,"0128b")[::-1]))
    h = 2*len(runs)-(row&1)
    t = z = 0
    for group in runs:
        length = len(group[0])
        t += min(2,length) if group.start() else 1
        z += int(group.start()!=0 and length>=3)
    return (d%4, d%2, h%2, t%2, int(z%2 and (t-z)%2))


KEYS = ("rem4","odd_single","odd_runs","odd_shared","both_odd")


def aggregate(r):
    words,_ = contents(r)
    counters = list(zip(*(counts(w) for w in words),strict=True))
    return dict(case=r["case"],**dict(zip(KEYS,map(sum,counters),strict=True)))


def pricing(r,v):
    m,d,h,t = (int(r[k]) for k in ("m","nnz","runs","terms"))
    rem,os,oh,ot,z = (int(v[k]) for k in KEYS)
    require(0<=rem<=3*m and rem<=d and (d-rem)%4==0,"degrees")
    require(0<=z<=m-ot and all(0<=o<=m and o<=x and (x-o)%2==0
                              for x,o in ((d,os),(h,oh),(t,ot))),"parity")
    pair = lambda n,o: 14*m+6*n-o
    return {"index":14*m+18*((d-rem)//4)+6*rem,
            "single":pair(d,os),"runs":pair(h,oh),
            "split":19*m+6*t-ot-2*z,
            "separate":pair(t,ot),"shared":pair(t,ot)}


def report(rows,terms,table):
    overhead = {}
    counts = {(r["case"],r["method"]):int(r["insns"]) for r in table if r["phase"]=="full"}
    require(len(counts)==len(rows)*len(NAMES),"trace roster")
    for r,v in zip(rows,terms,strict=True):
        c = r["case"]
        require(c==v["case"],"counter order")
        price = pricing(r,v)
        for mode in MODES:
            measured = counts[c,mode]
            startup = overhead.setdefault(mode,measured-price[mode])
            require(startup>0 and startup+price[mode]==measured,f"{c} {mode} formula")
            yield dict(case=c,method=mode,fixed=startup,row_loop=price[mode],total=measured)


def main(args):
    require(not args.offline or args.check,"offline requires check")
    rows = read(ROOT/"cases.csv")
    terms = read(ROOT/"parity.csv") if args.offline else list(map(aggregate,rows))
    output(ROOT/"parity.csv",terms,args.check)
    results = list(report(rows,terms,read(ROOT/"arm/counts.csv")))
    output(ROOT/"prices.csv",results,args.check)
    print("fixed",{r["method"]:r["fixed"] for r in results[:len(MODES)]},
          "further matches",len(results)-len(MODES))


if __name__=="__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--offline",action="store_true")
    cli.add_argument("--check",action="store_true")
    main(cli.parse_args())
