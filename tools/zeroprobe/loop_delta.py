"""Relate instruction reordering to cycles, dependency stalls and data-cache misses."""
from argparse import ArgumentParser
from decimal import Decimal

from build_probe import ROOT, require
from row_compact import read
from row_order import output
from schedule import BASE

CONTRASTS = {
    "bias": ("early","control","loops"),
    "quads": ("hide","plain","groups"),
}


def per(x,n):
    # Blank instead of assigning a price to an unexecuted loop.
    return f"{x/n:.6f}" if n else ""


def rows(family):
    key,ref,field = CONTRASTS[family]
    directory = ROOT/"results/row-order"/family
    cases = read(directory/"cases.csv")
    counts = {r["case"]:int(r["groups"]) for r in read(directory/"plans.csv")
              if r["method"]=="jump"} if family=="quads" else {r["case"]:int(r[field]) for r in cases}
    series = len(read(BASE/family/"clock.csv"))
    data = read(BASE/family/"timings.csv")
    raw = {(x["case"],x["method"]):x for x in data}
    require(series in (2,4) and len(counts)==len(cases)==42 and len(raw)==len(data),"incomplete series")
    answer = []
    for case in cases:
        c = case["case"]
        n,loops = int(case["m"]),counts[c]
        a,b = raw[c,key],raw[c,ref]
        for f in ("insns","left_B","work_B","reps"):
            require(int(a[f])==int(b[f]),"unequal controls "+f)
        row = dict(case=c,band=case["band"],m=n,loops=loops,loops_per_row=per(Decimal(loops),n))
        for i in range(1,series+1):
            require(int(a[f"valid{i}"])>0 and int(b[f"valid{i}"])>0,"no valid series")
            for metric in ("cycles","dep","miss"):
                col = metric+str(i)
                diff = Decimal(b[col])-Decimal(a[col])
                row[col] = f"{diff:.6f}"
                row[metric+"_row"+str(i)] = per(diff,n)
                row[metric+"_loop"+str(i)] = per(diff,loops)
        answer.append(row)
    return answer


def main(family,check):
    records = rows(family)
    output(BASE/family/"loop_delta.csv",records,check)
    print(family,len(records),"matched cases",sum(r["loops"] for r in records),"loop iterations")


if __name__=="__main__":
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("family",choices=CONTRASTS)
    parser.add_argument("--check",action="store_true")
    args = parser.parse_args()
    main(args.family,args.check)
