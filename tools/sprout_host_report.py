"""Compare the eligible single-thread planning runs without choosing a fast repetition."""
from argparse import ArgumentParser
from collections import Counter
from decimal import Decimal
from statistics import median

from arbor_host import BASE, SPROUT, audit, combine, paired, read, require
from row_order import output

ROOT = BASE.parent/"sprout/host"
PAIRS = ("sized/center","quick/sized","quick/center","combined/quick","joined/combined",
         "joined/quick","joined/sized")


def values(row,stem):
    return [Decimal(row[stem+str(i)]) for i in (1,2)]


def compare(costs,pairs):
    indexed = {(r["case"],r["method"]):r for r in costs}
    require(len(indexed)==len(costs)==42*len(SPROUT),"host coverage")
    tables = [{(r["case"],r["method"]):r for r in group} for group in pairs]
    def alloc(c,m):
        return median(v for t in tables for v in values(t[c,m],"allocated_B"))

    comparisons = []
    for c in dict.fromkeys(c for c,m in indexed):
        for pair in PAIRS:
            x,y = pair.split("/")
            a,b = indexed[c,x],indexed[c,y]
            require(a["band"]==b["band"],"different bands")
            t = dict(case=c,band=a["band"],method=x,reference=y,
                     method_pairs=a["valid_pairs"],reference_pairs=b["valid_pairs"],
                     method_B=f"{alloc(c,x):.3f}",reference_B=f"{alloc(c,y):.3f}")
            if a["status"]!="ok" or b["status"]!="ok":
                t.update(speed="",low="",high="",result="excluded")
            else:
                am,bm = Decimal(a["representative_ns"]),Decimal(b["representative_ns"])
                lo,hi = Decimal(b["low_ns"])/Decimal(a["high_ns"]),Decimal(b["high_ns"])/Decimal(a["low_ns"])
                require(lo<=bm/am<=hi,"bounds")
                t.update(speed=f"{bm/am:.6f}",low=f"{lo:.6f}",high=f"{hi:.6f}",
                         result="faster" if 20*lo>21 else "slower" if 21*hi<20 else "held")
            comparisons.append(t)
    return comparisons


def summary(rows):
    for pair in PAIRS:
        x,y = pair.split("/")
        for band in ("all","public","uci","mnist","columns","pieces","held"):
            def which(r):
                if band=="all":
                    return True
                if band in ("uci","mnist"):
                    return r["case"].startswith("arbor-corpus-"+band+"-")
                if band=="pieces":
                    return r["band"].startswith("piece")
                if band=="held":
                    return r["band"] in ("cloud","few","iid")
                return r["band"]==band
            sub = [r for r in rows if (r["method"],r["reference"])==(x,y) and which(r)]
            require(len(sub)==dict(all=42,public=14,uci=7,mnist=7,columns=7,pieces=12,held=9)[band],"band")
            scores = Counter(r["result"] for r in sub)
            valid = [r for r in sub if r["result"]!="excluded"]
            speed = median(Decimal(r["speed"]) for r in valid) if valid else None
            yield dict(band=band,method=x,reference=y,n=len(sub),usable=len(valid),
                       median="" if not valid else f"{speed:.6f}",faster=scores["faster"],
                       slower=scores["slower"],held=scores["held"],excluded=scores["excluded"],
                       one_pair=sum(min(r["method_pairs"],r["reference_pairs"])==1 for r in valid),
                       method_B=f"{sum(Decimal(r['method_B']) for r in valid):.3f}",
                       reference_B=f"{sum(Decimal(r['reference_B']) for r in valid):.3f}")


def verify(series,check):
    cases = read(BASE/"cases.csv")
    raw = [audit(cases,read(ROOT/f"run{i}.csv"),i,SPROUT) for i in range(1,series+1)]
    require(len({(r["go"],r["system"],r["arch"]) for r,_ in raw})==1,"changed platform")
    paired_rows = [paired(cases,raw[i][1],raw[i+1][1],SPROUT) for i in range(0,series,2)]
    missing = sum(not r["valid_pairs"] for r in combine(paired_rows[:2]))
    require(series==(6 if missing else 4),"unexpected continuation after first two pairs")
    require(not (ROOT/f"run{series+1}.csv").exists(),"other series present")
    costs = combine(paired_rows)
    output(ROOT/"costs.csv",costs,True)
    comp = compare(costs,paired_rows)
    output(ROOT/"comparisons.csv",comp,check)
    output(ROOT/"bands.csv",summary(comp),check)
    print("initial missing",missing,"final status",Counter(r["status"] for r in costs),
          "pair coverage",Counter(r["valid_pairs"] for r in costs))


if __name__=="__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--series",type=int,choices=(4,6),required=True)
    cli.add_argument("--check",action="store_true")
    args = cli.parse_args()
    verify(args.series,args.check)
