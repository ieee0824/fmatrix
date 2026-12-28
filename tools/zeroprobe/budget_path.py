"""Compare the choices before and after relaxing a left storage limit.

The method picked from instruction counts is fixed before timing. The
observed minimum is an oracle over all methods admissible at that limit.
"""
from argparse import ArgumentParser
from collections import defaultdict
from fractions import Fraction

from book_report import BASE, LIMIT, ROOT, fmt, output, read, require, timings
from limits_report import CAPS, LEFT, SCOPES, choices


def evaluate(family, panels, plans, measures):
    by_case = defaultdict(dict)
    for row,eligible in choices(family,panels,plans):
        if row["scope"] != "all":
            continue
        key = row["case"],row["kind"],row["cap_B"]
        levels = by_case[key]
        require(row["left_per_row"] not in levels,"duplicate budget")
        levels[row["left_per_row"]] = row["method"],eligible
    levels = [x for x in LEFT[family] if x>0]+[0]
    require(levels[:-1] == sorted(levels[:-1]),"budget order")
    require(len(by_case)==len(panels)*len(CAPS),"budgets")
    data = defaultdict(list)
    for (c,kind,cap),options in by_case.items():
        for metric,(product,_) in measures.items():
            previous,prior = (),""
            for left in levels:
                name,legal = options[left]
                require(set(previous).issubset(legal),"non-nested options")
                for band in ("all",kind):
                    key = metric,cap,left,band
                    group = data[key]  # Keep empty scopes visible.
                    if not legal:
                        continue
                    selected = product[c,name]
                    best = min(product[c,n] for n in legal)
                    require(0<best<=selected,"nonpositive time")
                    group.append((selected,best,product[c,prior] if previous else None))
                previous,prior = legal,name
    out = []
    for (metric,cap,left,kind),sample in data.items():
        matched = [(a,b) for a,_,b in sample if b is not None]
        chosen = sum((a for a,_,_ in sample),Fraction())
        oracle = sum((b for _,b,_ in sample),Fraction())
        out.append(dict(metric=metric,cap_B=cap,left_per_row=left,kind=kind,n=len(sample),
                        chosen_ms=fmt(chosen/1000000),oracle_ms=fmt(oracle/1000000),
                        optimal=sum(a==b for a,b,_ in sample),
                        prev_n=len(matched),faster_5=sum(a*LIMIT<b for a,b in matched),
                        slower_5=sum(a>b*LIMIT for a,b in matched)))
    return out


def main(family, check=False):
    source = ROOT/"results/row-order"/family
    target = BASE/family
    measured = timings(read(target/"timings.csv"),len(read(target/"clock.csv")))
    rows = evaluate(family,read(source/"cases.csv"),read(source/"plans.csv"),measured)
    output(target/"budget_path.csv",rows,check)
    print(family,len(rows),"product totals by left limit")


if __name__ == "__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("family",choices=SCOPES)
    cli.add_argument("--check",action="store_true")
    main(**vars(cli.parse_args()))
