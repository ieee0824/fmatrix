"""Conservative reuse ranges from independent host and board time medians."""
from argparse import ArgumentParser
from collections import defaultdict
from decimal import Decimal
from pathlib import Path

from build_probe import NAMES, inventory, require
from effects import bands
from row_compact import read
from row_order import output
from schedule import BASE

ROOT = Path(__file__).resolve().parents[2]
HOST = ROOT/"results/row-order/arbor"
REPEATS = tuple(1<<k for k in range(11))
MARGINS = (0,5)
MODES = ("ready","one","all")
PAIRS = {
    "arbor":tuple((x,y) for x in ("center","narrow")
                   for y in ("index","word4","word-rot","direct-or-csr","dense"))+
            tuple((x,"index") for x in ("positive","tree","hybrid","lengths")),
    "bias":tuple(("early",y) for y in ("index","word4","word-rot","dense")),
    # Additional sensitivity check. Compare only against methods with
    # no host search so a shared search is never counted twice.
    "quads":tuple(("jump",y) for y in ("index","word4","word-rot","choose","tile-jump","dense")),
    "tiles":tuple(("early",y) for y in ("fixed","sample","choose","paired","ahead","offsets",
                                        "index","word4","word-rot")),
}
SEARCH = {"tree":"tree","positive":"positive","center":"center","hybrid":"hybrid",
          "narrow":"hybrid","lengths":"hybrid","early":"center","jump":"center"}


def interval(start,slope):
    """All positive integer r for which start+slope*r is strictly positive."""
    if slope>0:
        return max(1,(-start)//slope+1),None
    if slope==0:
        return (1,None) if start>0 else None
    last = (start-1)//(-slope)
    return (1,last) if last>=1 else None


def wins(a,b,margin):
    """Require the maximum cost for a to clear the minimum for b at a ratio >1+margin/100."""
    ah,ax,at = a
    bh,bx,bt = b
    return interval(100*(bh+bx)-(100+margin)*(ah+ax),100*bt-(100+margin)*at)


def contains(span,n):
    return bool(span and n>=span[0] and (span[1] is None or n<=span[1]))


def scaled(s,us=False):
    # CSV times are in ns to 6 decimals. Work in exact 10^-6 ns units
    # solely to avoid boundary rounding. No such precision is claimed.
    d = Decimal(s)*(10**9 if us else 10**6)
    require(d.is_finite() and d>0 and int(d)==d,"missing or invalid time")
    return int(d)


def ns(x):
    return f"{x//10**6}.{x%10**6:06d}"


def host_costs():
    costs = {}
    for row in read(HOST/"host/costs.csv"):
        key = row["case"],row["method"]
        require(key not in costs and row["status"]=="ok" and int(row["valid_pairs"])>0,
                "incomplete host order")
        lo,med,hi = (scaled(row[c]) for c in ("low_ns","representative_ns","high_ns"))
        require(lo<=med<=hi and 10*hi<=11*lo,"inconsistent host costs")
        costs[key] = lo,hi
    expected = {(r["case"],m) for r in read(HOST/"cases.csv") for m in set(SEARCH.values())|{"all"}}
    require(set(costs)==expected,"incomplete host coverage")
    return costs


def band_times(row,series,high):
    require(series in (2,4),"incomplete board pair")
    select = max if high else min
    s = [scaled(row[f"setup_us{i}"],True) for i in range(1,series+1)]
    t = [scaled(row[f"stable_ns{i}"]) for i in range(1,series+1)]
    require(all(1<=int(row[f"valid{i}"])<=16 for i in range(1,series+1)),"no valid measurement")
    return select(s),select(t)


def model(case,name,row,series,host,mode,high):
    require(mode in MODES,"unknown scenario")
    h = 0
    if name in SEARCH and mode!="ready":
        h = host[case,"all" if mode=="all" else SEARCH[name]][int(high)]
    return (h,*band_times(row,series,high))


def report(family,times,series,costs):
    cases = inventory(offline=True,suite=family)
    require(family in NAMES and len(cases)==42,"experiment")
    measured = {(r["case"],r["method"]):r for r in times}
    expected = {(c["case"],m["method"]) for c in cases for m in c["methods"]}
    require(len(times)==len(measured) and expected==set(measured),"wrong series inventory")
    grouped = defaultdict(list)
    details = []
    for candidate,reference in PAIRS[family]:
        for mode in MODES:
            for r in cases:
                c = r["case"]
                band = bands(family,c,r["m"])
                a = model(c,candidate,measured[c,candidate],series,costs,mode,True)
                b = model(c,reference,measured[c,reference],series,costs,mode,False)
                for margin in MARGINS:
                    span = wins(a,b,margin)
                    if span is None:
                        first = last = ""
                    else:
                        first,last = span
                        if last is None:
                            last = "inf"
                    row = dict(case=c,band=band,method=candidate,reference=reference,search=mode,
                               margin_pct=margin,first=first,last=last)
                    for name,values in (("candidate_high",a),("reference_low",b)):
                        for k,v in zip(("host","setup","product"),values,strict=True):
                            row[f"{name}_{k}_ns"] = ns(v)
                    details.append(row)
                    for g in ("all",band):
                        grouped[candidate,reference,mode,margin,g].append(span)
    summary = []
    for (method,ref,mode,margin,band),spans in grouped.items():
        count = sum(s is not None for s in spans)
        unbounded = sum(s is not None and s[1] is None for s in spans)
        row = dict(method=method,reference=ref,search=mode,margin_pct=margin,band=band,n=len(spans),
                   never=len(spans)-count,finite=count-unbounded,persistent=unbounded)
        row.update({f"r{n}":sum(contains(s,n) for s in spans) for n in REPEATS})
        summary.append(row)
    return details,summary


def main(family,check):
    root = BASE/family
    audit = read(root/"clock.csv")
    require([int(r["series"]) for r in audit]==list(range(1,len(audit)+1)),"series order")
    details,summary = report(family,read(root/"timings.csv"),len(audit),host_costs())
    output(root/"recipe_ranges.csv",details,check)
    output(root/"recipe_bands.csv",summary,check)
    print(family,len(details),"ranges",len(summary),"summaries")


if __name__=="__main__":
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("family",choices=PAIRS)
    parser.add_argument("--check",action="store_true")
    args = parser.parse_args()
    main(args.family,args.check)
