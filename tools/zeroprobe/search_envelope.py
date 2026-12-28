"""Observed host bounds for single searches, with shared work counted consistently."""
from argparse import ArgumentParser
from collections import defaultdict
from fractions import Fraction

from build_probe import ROOT, inventory, require
from effects import bands, by_name
from recipe_cost import BASE, MARGINS, REPEATS, band_times, contains, ns, wins
from reuse import COMPACT512_TOTALS, PAIRS512_TOTALS, RIBBON_TOTALS, SPROUT_TOTALS, THREAD_TOTALS, UNFOLD_TOTALS
from row_compact import read
from row_order import output

ROW = ROOT/"results/row-order"
HOST = ROW/"sprout/host"
CLOCKS = ("wall","cpu")
LOCAL = {"dense","index","word4","word-rot","choose","tile-jump"}
BASELINE = {"early","jump","block","twice","sweep","sized","greedy","cross","together","expand",
            "clasp","reed","bridge","gap","pair","four","old3","oldtop",
            "free","one","bank","price","round8","round","pad3","pad7","pad"}
EXTENDED = {"empty3","serial","half","triple","top","join8","save8","batch",
            "fast-ahead","fast-serial","fast-top","fast-half","ahead"}
PAIRS = {"sprout":SPROUT_TOTALS+("sized/dense",), "ribbon":RIBBON_TOTALS,
         "thread":THREAD_TOTALS,"pairs512":PAIRS512_TOTALS,"compact512":COMPACT512_TOTALS,"unfold":UNFOLD_TOTALS}


def outward(raw,high):
    x = Fraction(raw)*10**6
    require(x>=1,"invalid host time")
    return -(-x.numerator//x.denominator) if high else x.numerator//x.denominator


def host_costs():
    from arbor_host import SPROUT
    official = {r["case"]:r["band"] for r in read(ROW/"arbor/cases.csv")}
    costs = {}
    for row in read(HOST/"all_batches.csv"):
        c,m = row["case"],row["method"]
        require((c,m) not in costs and int(row["batches"])==48 and official.get(c)==row["band"],
                "unexpected search or batch count")
        pair = {}
        for clock in CLOCKS:
            lo,mid,hi = [Fraction(row[clock+"_"+k]) for k in ("min","median","max")]
            require(lo<=mid<=hi,"unordered search")
            pair[clock] = (outward(lo,False),outward(hi,True))
        costs[c,m] = pair
    require(len(official)==42 and set(costs)=={(c,m) for c in official for m in SPROUT},
            "incomplete search roster")
    return costs


def sources(family):
    old = {r["source"]:r for r in read(ROW/"arbor/cases.csv")}
    mapping = {}
    roster = "pairs512" if family=="compact512" else family
    for r in read(ROW/roster/"cases.csv"):
        v = old[r["source"]]
        require(r["case"] not in mapping and all(v[k]==r[k] for k in ("inputs","answer","band","m","k")),
                "different left, right or expected product")
        mapping[r["case"]] = v["case"]
    require(len(mapping)==len(set(mapping.values()))==len(old)==42,"sources")
    return mapping


def scenarios(a,b):
    if a in EXTENDED or b in EXTENDED:
        return ("ready","joined","combined")
    return ("ready","quick","sized")


def search(name,mode):
    require(name in LOCAL|BASELINE|EXTENDED,"unregistered search needs for "+name)
    if name in LOCAL or mode=="ready":
        return ""
    if name in EXTENDED:
        require(mode in ("combined","joined"),"missing extension")
        return mode
    require(mode in ("quick","sized","combined","joined"),"missing base")
    return "sized" if mode=="sized" else "quick"


def joint(x,y):
    if not x or not y:
        return None
    lo = max(x[0],y[0])
    ends = [n for n in (x[1],y[1]) if n is not None]
    hi = min(ends) if ends else None
    return (lo,hi) if hi is None or lo<=hi else None


def clocks(costs,source,plan_a,plan_b):
    # At margin 0 equal searches cancel. At a positive margin the largest
    # common H imposes the strongest condition for the identical search.
    return [(costs[source,plan_a][k][1] if plan_a else 0,
             costs[source,plan_b][k][int(plan_a==plan_b)] if plan_b else 0)
            for k in CLOCKS]


def solve(row,a,b,host,margin):
    for side,(s,t) in (("candidate",a),("reference",b)):
        row[side+"_setup_ns"] = ns(s)
        row[side+"_product_ns"] = ns(t)
    spans = []
    for k,(x,y) in zip(CLOCKS,host,strict=True):
        row[k+"_candidate_ns"] = ns(x)
        row[k+"_reference_ns"] = ns(y)
        spans.append(wins((x,*a),(y,*b),margin))
    span = joint(*spans)
    for prefix,lim in zip(("wall_","cpu_",""),[*spans,span],strict=True):
        row[prefix+"first"] = lim[0] if lim else ""
        row[prefix+"last"] = ("inf" if lim[1] is None else lim[1]) if lim else ""
    return span


def report(family,times,series,costs):
    cases = inventory(offline=True,suite=family)
    ids = sources(family)
    measured = by_name(times,("case","method"))
    expected = {(r["case"],m["method"]) for r in cases for m in r["methods"]}
    require(expected==set(measured) and set(ids)=={r["case"] for r in cases},"missing timing")
    grouped = defaultdict(list)
    out = []
    for pair in PAIRS[family]:
        cand,ref = pair.split("/")
        for mode in scenarios(cand,ref):
            x,y = search(cand,mode),search(ref,mode)
            for item in cases:
                c = item["case"]
                host = clocks(costs,ids[c],x,y)
                band = bands(family,c,item["m"])
                a = band_times(measured[c,cand],series,True)
                b = band_times(measured[c,ref],series,False)
                for margin in MARGINS:
                    row = dict(case=c,band=band,method=cand,reference=ref,search=mode,margin_pct=margin,
                               candidate_search=x,reference_search=y)
                    span = solve(row,a,b,host,margin)
                    out.append(row)
                    for g in ("all",band):
                        grouped[cand,ref,mode,margin,g].append(span)
    summary = []
    for (cand,ref,mode,margin,g),spans in grouped.items():
        never = spans.count(None)
        persist = sum(s is not None and s[1] is None for s in spans)
        row = dict(method=cand,reference=ref,search=mode,margin_pct=margin,band=g,n=len(spans),
                   never=never,finite=len(spans)-never-persist,persistent=persist)
        row.update({f"r{n}":sum(contains(s,n) for s in spans) for n in REPEATS})
        summary.append(row)
    return out,summary


def main(family,check):
    data = BASE/family
    audit = read(data/"clock.csv")
    require([int(r["series"]) for r in audit]==list(range(1,len(audit)+1)),"series order")
    rows,summary = report(family,read(data/"timings.csv"),len(audit),host_costs())
    output(data/"search_ranges.csv",rows,check)
    output(data/"search_bands.csv",summary,check)
    print(family,len(rows),"two-clock intervals",len(summary),"summaries")


if __name__=="__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("family",choices=PAIRS)
    cli.add_argument("--check",action="store_true")
    args = cli.parse_args()
    main(args.family,args.check)
