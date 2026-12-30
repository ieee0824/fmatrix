"""Estimate the total for one left conversion and a fixed number of fresh rights."""
import argparse
import csv
import gzip
from collections import Counter, defaultdict
from statistics import median

from single import collect
from tern_product import ROOT, CLOCKS, SCHEDULES, audit, elapsed, require, save
from tern_series import classify

COUNTS = (1,2,4,8,16,32,64,128,512,2048)
WIDE = (("halves","base4"), ("halves","six"), ("halves","best8"),
        ("base4","best8"), ("halves","auto"))
TAIL = (("over5","halves"), ("over5","base4"), ("over5","best8"), ("base4","best8"))
STREAM = (("b48","best8"), ("f40","best8"), ("s30","best8"),
          ("b48","auto"), ("f40","auto"), ("s30","auto"),
          ("f40","b48"), ("f40","s30"), ("s30","b48"))
EDGE = (("o40","best8"), ("o30","best8"), ("b48","best8"),
        ("o40","f40"), ("o30","s30"), ("o40","b48"), ("o30","b48"))
SUITES = {"wing":WIDE, "wingtail":TAIL, "strips":STREAM, "stripedge":EDGE,
          "patch": tuple((a,b) for a in ("pairfix","delayed","repair")
                         for b in ("all8","look40","scan64","signedcsr","b48","nine36")) +
                   (("pairfix","repair"),("pairfix","delayed"),("fastrepair","repair")),
          "routing": tuple(("indexed",b) for b in ("all8","look40","scan64","linear","indexedall",
                                                    "indexlookup","orient","repair","signedcsr","b48","nine36")) +
                     (("scan64","linear"),("scan64","look40"),("indexedall","look40")),
          "rescue": tuple((a,b) for a in ("orient","repair")
                          for b in ("all8","linear","look40","signedcsr","b48","nine36")) +
                    (("orient","repair"),),
          "linear": tuple(("linear",b) for b in ("all8","look40","splitlookup","sh40","b48","nine36")),
          "together": tuple(("together",b) for b in ("all8","nine36","route","cover","fringe","apart","pairs")) +
                      (("pairs","all8"),("fringe","all8")),
          "together4": tuple(("together",b) for b in ("best8","nine18","route","cover","fringe","apart","pairs")) +
                       (("pairs","best8"),("fringe","best8")),
          "fringe": tuple(("fringe", b) for b in ("all8","nine36","cover","route","fringe128")) +
                    (("nine36","all8"),("route","all8")),
          "fringe4": tuple(("fringe", b) for b in ("best8","nine18","cover","route","fringe128")) +
                     (("nine18","best8"),("route","best8")),
          "edgerule": (("route","all8"),("route","nine36"),("route","cover"),("cover","nine36"),("nine36","all8")),
          "edgerule4": (("route","best8"),("route","nine18"),("route","cover"),("cover","nine18"),("nine18","best8")),
          "cover": tuple(("cover",b) for b in ("all8","nine36","b48","s30","o30"))+ (("nine36","all8"),),
          "cover4": tuple(("cover",b) for b in ("best8","nine18","pair","six","over6"))+ (("nine18","best8"),),
          "nine": tuple((a,b) for a in ("nine18","nine36")
                        for b in ("all8","s30","look30","b48","auto")) +
                  (("nine36","nine18"),("s30","all8"),("look30","all8"),("b48","all8")),
          "nine4": tuple(("nine18",b) for b in ("best8","base4","pair","look","halves","auto")) +
                   (("pair","best8"),("base4","best8"),("look","best8")),
          "radix": tuple((a,b) for a in ("look30","sh30","look40","sh40")
                         for b in ("all8","s30","b48")) + (("s30","all8"),("b48","all8")),
          "radwide": tuple((a,b) for a in ("look","shift")
                           for b in ("best8","halves","short","base4")) + (("base4","best8"),),
          "sum2":(("added","direct"),("added","auto"),("added","best8"),("added","all8"))}


def references(first, name):
    if name not in ("best8","all8"):
        return (name,)
    choices = [key for key in ("pinned","vec8","tile8") if key in first]
    require("dense" in first and len(choices)==1,"INT8 reference roster")
    if name=="all8":
        require("row8" in first,"direct INT8 control")
        return "dense",choices[0],"row8"
    return "dense",choices[0]


def show(value):
    return "%.6f"%value


def estimates(group,names,pairs,measure=elapsed):
    """Per-method median of forward/reverse averages in the same pairs."""
    sample=[[group[i,j][x] for j in (0,1) for x in names] for i in range(pairs)]
    keep=[i for i,q in enumerate(sample) if not any(v["flag"] for v in q)]
    values={}
    for rule,indices in (("all",range(pairs)),("clean",keep)):
        if len(indices)<2:
            continue
        for clock in CLOCKS:
            values[rule,clock]=tuple(
                median((measure(group[i,0][x],clock)+measure(group[i,1][x],clock))/2
                       for i in indices) for x in names)
    return len(keep),values


# free=0 charges each conversion, 1 starts with every reference already
# packed, 2 waives just the copy of the final, original row-major operand.
ROW_ONLY = 2


def preparation_modes(suite, reference):
    if reference=="all8" and suite in ("radix","nine","cover","edgerule","fringe","together","linear","rescue","routing","patch"):
        return (0,1,ROW_ONLY)
    return (0,1) if reference in ("best8","all8") else (0,)


def ratios(pack,product,uses,free=False):
    require(uses>0 and len(pack)==len(product)>=2,"invalid amortization")
    trial=pack[0]+uses*product[0]
    require(free in (0,1,ROW_ONLY) and (free!=ROW_ONLY or len(pack)==4),"invalid preparation mode")
    reference=min((0 if free==1 or (free==ROW_ONLY and i==3) else p)+uses*t
                  for i,(p,t) in enumerate(zip(pack[1:],product[1:],strict=True),1))
    return reference/trial


def combine(prep,mul,uses,free):
    rows=defaultdict(list)
    for p in prep:
        for t in mul:
            for key in sorted(p.keys()&t.keys()):
                rows[key].append(ratios(p[key],t[key],uses,free))
    enough=all(len(rows[r,c])==len(prep)*len(mul) for r in ("all","clean") for c in CLOCKS)
    raw=rows["all","wall_ns"]
    require(len(raw)==len(prep)*len(mul),"incomplete raw trial")
    vals=[r for row in rows.values() for r in row]
    return dict(raw=show(median(raw)),
                clean=show(median(rows["clean","wall_ns"])) if enough else "",
                minimum=show(min(vals)) if enough else "",maximum=show(max(vals)) if enough else "",
                result=classify(enough,vals))


def aggregate(rows):
    collection=defaultdict(list)
    for r in rows:
        for width in (0,r["n"]):
            key=(r["method"],r["reference"],r["free"],r["uses"],width)
            collection[key].append(r)
    for (a,b,free,uses,n),pool in sorted(collection.items()):
        counts=Counter(r["result"] for r in pool)
        valid=[r for r in pool if r["clean"]]
        yield dict(method=a,reference=b,free=free,uses=uses,n=n,cases=len(pool),
                   all_wall=show(median(float(r["raw"]) for r in pool)),
                   same_wall=show(median(float(r["raw"]) for r in valid)) if valid else "",
                   clean_wall=show(median(float(r["clean"]) for r in valid)) if valid else "",
                   **{v:counts[v] for v in ("faster","slower","held","insufficient")})


def observations(suite,measure=elapsed):
    data = defaultdict(list)
    folder = ROOT/suite
    for phase, runs, pairs in SCHEDULES[suite][2]:
        for i in range(1,runs+1):
            with gzip.open(folder/f"{phase}{i}.csv.gz", "rt") as f:
                rows = list(csv.DictReader(f))
            audit(rows,suite,phase,i,pairs)
            for key,group in collect(rows).items():
                first = group[0,0]
                m,k,n = [int(first["auto"][x]) for x in ("m","k","n")]
                for a,b in SUITES[suite]:
                    refs=references(first,b)
                    if ROW_ONLY in preparation_modes(suite,b):
                        require(len(refs)==3 and refs[-1]=="row8","raw INT8 must be the last control")
                    data[key[0],m,k,n,a,b,refs,phase].append(estimates(group,(a,*refs),pairs,measure))
    cases=sorted({key[:-1] for key in data})
    require(len(cases)==SCHEDULES[suite][0]*len(SUITES[suite]),"incomplete suite")
    for key in cases:
        prep,mul=[data[key+(phase,)] for phase in ("pack","mul")]
        require(len(prep)==2 and len(mul)==3,"series count")
        yield key,prep,mul


def report(suite,check):
    folder=ROOT/suite
    out=[]
    for (c,m,k,n,a,b,_),prep,mul in observations(suite):
        for free in preparation_modes(suite,b):
            for uses in COUNTS:
                result=combine([v for _,v in prep],[v for _,v in mul],uses,free)
                out.append(dict(case=c,m=m,k=k,n=n,method=a,reference=b,free=free,uses=uses,
                                prep_kept=min(i for i,_ in prep),mul_kept=min(i for i,_ in mul),**result))
    save(folder/"totals.csv",out,check)
    save(folder/"reuse.csv",list(aggregate(out)),check)
    print(suite,len(out),"modeled totals")


if __name__=="__main__":
    cli=argparse.ArgumentParser(description=__doc__)
    cli.add_argument("--check",action="store_true")
    cli.add_argument("suites",nargs="*",metavar="SUITE",help="default: all archived suites")
    args=cli.parse_args()
    for name in args.suites or SUITES:
        if name not in SUITES:
            cli.error("unknown suite: "+name)
        report(name,args.check)
