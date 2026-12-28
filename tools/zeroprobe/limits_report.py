"""Select with the retained left and live right table capped separately.
Compare the same decisions with QEMU, or with each Zero series individually.
"""
from argparse import ArgumentParser
from collections import defaultdict

from book_report import (ROOT, BASE, PUBLIC, choose, counters, fmt, output, read,
                         require, score, timings, unique)
from row_gray_plan import CONTROLS, ADDED
from row_narrow_plan import NAMES as NARROW, SIGNS

CAPS = (2048,4096)
# Zero means no left limit. Split the consecutive rosters only at the
# boundary between previously measured readers and the new candidates.
LEFT = {"gray":(0,30,32),"narrow":(0,26,30,32),"bipolar":(0,16,20,32)}
SCOPES = {"gray":{"old":CONTROLS,"new":ADDED,"all":CONTROLS+ADDED},
          "narrow":{"old":NARROW[:-8],"new":NARROW[-8:],"all":NARROW},
          "bipolar":{"old":SIGNS[:-4],"new":SIGNS[-4:],"all":SIGNS}}


def eligible(names,plans,m,cap,limit):
    return tuple(n for n in names if int(plans[n]["work_B"])<=cap and
                 (not limit or int(plans[n]["left_B"])<=m*limit))


def pick(legal,plans):
    # No dependence on the order of execution, a right operand, instruction
    # traces, timings or the Go wrapper. Break ties by roster order.
    return min(legal,key=lambda n:int(plans[n]["kernel"]),default="")


def choices(family,panels,plans):
    scopes = SCOPES[family]
    index = unique(plans,("case","method"))
    require(len(panels)==len(unique(panels,("case",))) and
            set(index)=={(p["case"],m) for p in panels for m in scopes["all"]},"plan roster")
    for row in panels:
        c,m = row["case"],int(row["m"])
        data = {n:index[c,n] for n in scopes["all"]}
        require(m>0 and all(int(v["kernel"])>0 and int(v["left_B"])>=0 and
                            int(v["work_B"])>=0 for v in data.values()),"plan bounds")
        kind = "public" if row["band"] in PUBLIC else "synthetic"
        for cap in CAPS:
            for limit in LEFT[family]:
                for scope,names in scopes.items():
                    legal = eligible(names,data,m,cap,limit)
                    chosen = pick(legal,data)
                    p = data.get(chosen,{})
                    yield dict(case=c,kind=kind,cap_B=cap,left_per_row=limit,scope=scope,
                               candidates=len(legal),method=chosen,left_B=p.get("left_B",""),
                               work_B=p.get("work_B",""),kernel=p.get("kernel","")),legal


def evaluate(family,panels,plans,measures):
    trials = list(choices(family,panels,plans))
    keys = {(p["case"],p["method"]) for p in plans}
    summary,rows = [],[]
    for metric,(product,setup) in measures.items():
        require(product.keys()==setup.keys()==keys and
                all(q>0 for q in (*product.values(),*setup.values())),"observations")
        groups = defaultdict(list)
        for r,legal in trials:
            c,n = r["case"],r["method"]
            best,ratio = "",None
            if n:
                best,ratio = choose(n,legal,{a:product[c,a] for a in legal})
            rows.append(dict(metric=metric,**r,first_best=best,ratio=fmt(ratio) if n else "",
                             optimal=int(ratio==1) if n else ""))
            for kind in ("all",r["kind"]):
                groups[r["cap_B"],r["left_per_row"],r["scope"],kind].append(ratio)
        for (cap,limit,scope,kind),obs in groups.items():
            values = [q for q in obs if q is not None]
            fields = score(values) if values else dict(n=0,best=0,within=0,median_pct="",max_pct="")
            summary.append(dict(metric=metric,cap_B=cap,left_per_row=limit,scope=scope,
                                kind=kind,cases=len(obs),ineligible=len(obs)-len(values),**fields))
    return rows,summary


def main(family,check,instructions=False):
    source = ROOT/"results/row-order"/family
    if instructions:
        root = source/"arm"
        measures = counters(read(root/"counts.csv"))
    else:
        root = BASE/family
        measures = timings(read(root/"timings.csv"),len(read(root/"clock.csv")))
    rows,summary = evaluate(family,read(source/"cases.csv"),read(source/"plans.csv"),measures)
    output(root/"limits.csv",rows,check)
    output(root/"limits_summary.csv",summary,check)
    print(family,len(rows),"decisions including infeasible cases")


if __name__=="__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("family",choices=SCOPES)
    cli.add_argument("--check",action="store_true")
    cli.add_argument("--instructions",action="store_true")
    main(**vars(cli.parse_args()))
