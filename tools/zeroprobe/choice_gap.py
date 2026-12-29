"""Separate the gain in admissible methods from the gain in choosing them."""
from argparse import ArgumentParser
from collections import defaultdict
from fractions import Fraction

from book_report import BASE, LIMIT, ROOT, fmt, output, read, require, timings
from limits_report import SCOPES, choices


def compare(panels,prices):
    # Missing options never count as zero-cost products.
    subtotal=defaultdict(list)
    for (case,cap,left),(kind,old,all_methods) in panels.items():
        require(set(old).issubset(all_methods),"nested rosters")
        for key in ("all",kind):
            values=subtotal[cap,left,key]
            if not old:
                values.append("new_only" if all_methods else "neither")
                continue
            def cost(legal):
                return prices[case,legal[0]],min(prices[case,q] for q in legal)
            a,b=cost(old)
            c,d=cost(all_methods)
            require(0<d<=b<=a and d<=c,"invalid product costs")
            values.append((a,b,c,d))
    for (cap,left,kind),items in subtotal.items():
        avail=[r for r in items if isinstance(r,tuple)]
        o,p,n,q=(sum((r[i] for r in avail),Fraction()) for i in range(4))
        def ms(v):
            return fmt(v/1000000) if avail else ""
        yield dict(cap_B=cap,left_per_row=left,kind=kind,both=len(avail),
                   new_only=items.count("new_only"),neither=items.count("neither"),
                   chosen_old_ms=ms(o),chosen_all_ms=ms(n),
                   best_old_ms=ms(p),best_all_ms=ms(q),
                   choice_improvement_ms=ms((o-p)-(n-q)),available_improvement_ms=ms(p-q),
                   total_improvement_ms=ms(o-n),
                   faster_5=sum(a>c*LIMIT for a,_,c,_ in avail),
                   slower_5=sum(c>a*LIMIT for a,_,c,_ in avail),
                   best_faster_5=sum(b>d*LIMIT for _,b,_,d in avail))


def evaluate(family,cases,plans,measures):
    by_case=defaultdict(dict)
    for row,allowed in choices(family,cases,plans):
        key=row["case"],row["cap_B"],row["left_per_row"]
        chosen=row["method"]
        require(bool(chosen)==bool(allowed) and (not chosen or chosen in allowed),"plan selection")
        # The chosen name comes first. Preserve all others for the minimum.
        ordered=tuple(sorted(allowed,key=lambda n:n!=chosen))
        by_case[key][row["scope"]]=ordered
        by_case[key]["kind"]=row["kind"]
    data={k:(r["kind"],r["old"],r["all"]) for k,r in by_case.items()}
    return [dict(metric=key,**r) for key,(cost,_) in measures.items() for r in compare(data,cost)]


def main(family,check=False):
    src=ROOT/"results/row-order"/family
    dst=BASE/family
    costs=timings(read(dst/"timings.csv"),len(read(dst/"clock.csv")))
    rows=evaluate(family,read(src/"cases.csv"),read(src/"plans.csv"),costs)
    output(dst/"choice_gap.csv",rows,check)
    print(family,len(rows),"before/after comparisons")


if __name__=="__main__":
    cli=ArgumentParser(description=__doc__)
    cli.add_argument("family",choices=SCOPES)
    cli.add_argument("--check",action="store_true")
    main(**vars(cli.parse_args()))
