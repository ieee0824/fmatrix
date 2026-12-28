"""Post hoc stress test using even the flagged Mac batches, both clocks separately."""
from argparse import ArgumentParser
from collections import defaultdict
from fractions import Fraction
from statistics import median

from arbor_host import BASE, SPROUT, audit, read, require
from row_order import output
from sprout_host_report import ROOT, PAIRS


def interval(records,col):
    xs = [Fraction(int(x[col]),int(x["reps"])) for x in records]
    return min(xs),median(xs),max(xs)


def relation(x,y):
    # The ratio is reference time / candidate time.
    if all(20*y[k][0]>21*x[k][2] for k in ("wall","cpu")):
        return "faster"
    if all(20*x[k][0]>21*y[k][2] for k in ("wall","cpu")):
        return "slower"
    return "overlap"


def summary(cases,inputs):
    data = defaultdict(list)
    require(len(inputs)==6,"six host series")
    for i,items in enumerate(inputs,1):
        audit(cases,items,i,SPROUT)
        for r in items:
            data[r["case"],r["method"]].append(r)
    totals,details = [],[]
    for r in cases:
        names = {}
        for m in SPROUT:
            xs = data[r["case"],m]
            require(len(xs)==48,"incomplete stress test")
            names[m] = {key:interval(xs,col) for key,col in
                        (("wall","wall_ns"),("cpu","cpu_ns"),("arena","allocated_B"))}
            span = dict(case=r["case"],band=r["band"],method=m,batches=len(xs))
            for k,vals in names[m].items():
                for suffix,u in zip(("min","median","max"),vals,strict=True):
                    span[k+"_"+suffix] = str(u)
            totals.append(span)
        for pair in PAIRS:
            a,b = pair.split("/")
            x,y = names[a],names[b]
            row = dict(case=r["case"],band=r["band"],method=a,reference=b,result=relation(x,y))
            for k in ("wall","cpu"):
                row[k+"_low"] = str(y[k][0]/x[k][2])
                row[k+"_high"] = str(y[k][2]/x[k][0])
            details.append(row)
    return totals,details


def main(check):
    cases = read(BASE/"cases.csv")
    rows = [read(ROOT/f"run{i}.csv") for i in range(1,7)]
    spans,details = summary(cases,rows)
    output(ROOT/"all_batches.csv",spans,check)
    output(ROOT/"separation.csv",details,check)
    for pair in PAIRS:
        x,y = pair.split("/")
        for band in ("public","all"):
            sub = [r for r in details if (r["method"],r["reference"])==(x,y) and (band=="all" or r["band"]==band)]
            counts = [sum(r["result"]==k for r in sub) for k in ("faster","slower","overlap")]
            low = median(min(Fraction(r[k+"_low"]) for k in ("wall","cpu")) for r in sub)
            print(band,pair,*counts,"median of low ratios",round(float(low),4))


if __name__=="__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--check",action="store_true")
    main(cli.parse_args().check)
