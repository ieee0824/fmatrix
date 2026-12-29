"""Exact integer range of reuse counts beating every available reference.

Use all clocks, both load filters (all pairs / jointly clean pairs), and
the Cartesian product of preparation and multiplication series. This is
a deterministic cost model on observed medians, not a confidence interval.
"""
import argparse
import csv
from collections import Counter, defaultdict
from fractions import Fraction

from tern_payback import COUNTS, ROW_ONLY, observations, preparation_modes
from tern_product import CLOCKS, ROOT, require, save


def elapsed_fraction(row, clock):
    return Fraction(int(row[clock]),int(row["reps"])*int(row["per_rep"]))


def solve(lines):
    """Intersect a+b*N>0 for integer N>=1. None for an open upper end."""
    lo,hi=1,None
    source_lo,source_hi="positive",""
    for a,b,name in lines:
        if b>0:
            cut=(-a)//b+1
            if cut>lo:
                lo,source_lo=cut,name
        elif b<0:
            cut=-((-a)//(-b))-1
            if hi is None or cut<hi:
                hi,source_hi=cut,name
        elif a<=0:
            return "empty",None,None,name,name
    if hi is not None and hi<lo:
        return "empty",None,None,source_lo,source_hi
    return ("finite" if hi is not None else "unbounded"),lo,hi,source_lo,source_hi


def window(prep,products,refs,free):
    require(free in (0,1,ROW_ONLY) and (free!=ROW_ONLY or refs[-1]=="row8"),"preparation mode")
    lines=[]
    for i,(_,p) in enumerate(prep,1):
        for j,(_,t) in enumerate(products,1):
            for rule in ("all","clean"):
                for clock in CLOCKS:
                    key=rule,clock
                    if key not in p or key not in t:
                        return "insufficient",None,None,"",""
                    a,b=p[key],t[key]
                    require(len(a)==len(b)==len(refs)+1,"width of comparison")
                    for k,name in enumerate(refs,1):
                        cost=0 if free==1 or (free==ROW_ONLY and name=="row8") else a[k]
                        witness=f"{name}/{rule}/{clock}/p{i}/m{j}"
                        lines.append((20*cost-21*a[0],20*b[k]-21*b[0],witness))
    require(lines,"missing cost lines")
    return solve(lines)


def summarize(rows):
    groups=defaultdict(list)
    for r in rows:
        groups[r["n"],r["method"],r["reference"],r["free"]].append(r)
    for (n,a,b,free),items in sorted(groups.items()):
        hist=Counter(r["kind"] for r in items)
        sample=Counter()
        for r in items:
            if r["start"] is not None:
                for count in COUNTS:
                    if r["start"]<=count and (r["end"] is None or r["end"]>=count):
                        sample[count]+=1
        yield dict(n=n,method=a,reference=b,free=free,cases=len(items),
                   **{k:hist[k] for k in ("empty","finite","unbounded","insufficient")},
                   **{"at_"+str(v):sample[v] for v in COUNTS})


def analyze(suite,check):
    folder=ROOT/suite
    with (folder/"totals.csv").open() as f:
        decisions={(r["case"],r["method"],r["reference"],int(r["free"]),int(r["uses"])):r["result"]
                   for r in csv.DictReader(f)}
    out=[]
    for (c,m,k,n,a,b,refs),prep,mul in observations(suite,elapsed_fraction):
        for free in preparation_modes(suite,b):
            kind,lo,hi,left,right=window(prep,mul,refs,free)
            for u in COUNTS:
                result=decisions.pop((c,a,b,free,u))
                require((result=="insufficient")==(kind=="insufficient"),"coverage "+c)
                inside=lo is not None and lo<=u and (hi is None or u<=hi)
                require((result=="faster")==inside,f"inconsistent window {c} {a} {b} {free} {u}")
            out.append(dict(case=c,m=m,k=k,n=n,method=a,reference=b,free=free,kind=kind,
                            start=lo,end=hi,lower_witness=left,upper_witness=right))
    require(not decisions,"extra totals")
    save(folder/"windows.csv",out,check)
    save(folder/"window_counts.csv",list(summarize(out)),check)
    print(suite,len(out),"reuse windows verified at",len(out)*len(COUNTS),"sample points")


if __name__=="__main__":
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument("suites",nargs="+",choices=("radix","radwide","nine","nine4","cover","cover4","edgerule","edgerule4","fringe","fringe4","together","together4","linear","rescue","routing","patch"))
    parser.add_argument("--check",action="store_true")
    args=parser.parse_args()
    for name in args.suites:
        analyze(name,args.check)
