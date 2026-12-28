"""Fit one relative instruction price on book. Freeze choices before timing hold.

The fitting command reads the book timings and only left-side statistics from
both corpora. The separate score command checks the choices before it can
open the target timings. Ties use the original left/work/ordinal order.
"""
from argparse import ArgumentParser
from collections import defaultdict
from dataclasses import dataclass
from fractions import Fraction as Q
from itertools import groupby

from book_report import (BASE, ROOT, SUPPORTED, choose, fmt, matrix,
                         output, read, require, score, timings)
from trit_book_review import SCOPES, cost, grouped, named_cap, rank

ROOTS = ROOT / "results" / "row-order"
FOLDER = BASE / "mix-scale"
CAPS = (2048, 4096)
SCENARIOS = ("named", "actual")
SCOPES_TO_TEST = ("all", "control")


@dataclass(frozen=True)
class Event:
    cross: Q
    other_loss: Q
    mix_loss: Q
    label: str = ""


def calibrate(events):
    """Minimize the worst ratio on an open interval, in O(n log n).

    At price below cross the mixed traversal wins, above it the other
    family wins. At an exact tie either is allowed. An interior price of
    the returned feasible interval is insensitive to a small perturbation.
    """
    require(events and all(e.cross > 0 and min(e.mix_loss, e.other_loss) >= 1
                           for e in events), "invalid calibration event")
    ordered = sorted(events, key=lambda e: e.cross)
    # Every pair i,j with cross[i] <= cross[j] forces at least one of
    # other_loss[i] and mix_loss[j] in the worst case under perturbation.
    bound, first, witness = Q(0), None, None
    for _, items in groupby(ordered, key=lambda e: e.cross):
        block = list(items)
        head = max(block, key=lambda e: e.other_loss)
        if first is None or head.other_loss > first.other_loss:
            first = head
        last = max(block, key=lambda e: e.mix_loss)
        candidate = min(first.other_loss, last.mix_loss)
        if candidate > bound:
            bound, witness = candidate, (first, last)
    low = max((e.cross for e in ordered if e.mix_loss > bound), default=Q(0))
    high = min((e.cross for e in ordered if e.other_loss > bound), default=None)
    require(high is None or low < high, "empty price interval")
    return bound, low, high, witness


def interior(low, high):
    """A strict interior rational of minimum denominator via Stern-Brocot.

    Skip runs of mediants on the same side using exact divisions. The
    initial upper sentinel 1/0 denotes infinity.
    """
    require(low >= 0 and (high is None or low < high), "not an interval")
    a, b, c, d = 0, 1, 1, 0
    while True:
        mid = Q(a+c, b+d)
        if mid <= low:
            p, q = low.numerator, low.denominator
            step = (p*b-q*a)//(q*c-p*d)
            a, b = a+step*c, b+step*d
        elif high is not None and mid >= high:
            p, q = high.numerator, high.denominator
            step = (q*c-p*d)//(p*b-q*a)
            c, d = c+step*a, d+step*b
        else:
            return mid


@dataclass(frozen=True)
class Choice:
    case: str
    band: str
    cap_B: int
    scope: str
    limit: str
    allowed: tuple
    other: str
    mix: str
    cross: Q
    tie: str

    def select(self, price):
        if price == self.cross:
            return self.tie
        return self.mix if price < self.cross else self.other

    def record(self, price):
        return dict(case=self.case, band=self.band, cap_B=self.cap_B,
                    scope=self.scope, limit=self.limit, other=self.other, mix=self.mix,
                    cross=str(self.cross), tie=self.tie, price=str(price),
                    before=self.select(Q(1)), after=self.select(price))


def choices(family):
    require(family in SUPPORTED, "suite")
    a, b, pre = [read(ROOTS/family/(key+".csv")) for key in ("cases", "plans", "selected")]
    _, bands = matrix(a, b, pre)
    expected = {(r["case"], int(r["cap_B"]), r["scope"], r["limit"]): r["method"] for r in pre}
    plans = grouped(b)
    result = []
    for item in a:
        case = item["case"]
        prices = {m:cost(item, plans[case][m]) for m in SCOPES["all"]}
        for cap in CAPS:
            for scope in SCOPES_TO_TEST:
                for limit in SCENARIOS:
                    names = tuple(m for m in SCOPES[scope] if prices[m]["work_B"] <= cap
                                  and (limit == "actual" or named_cap(m) <= cap))
                    other, mix = [min((m for m in names if m.startswith("mix") == pick),
                                      key=lambda m: rank(prices[m])) for pick in (False,True)]
                    cross = Q(prices[other]["total"], prices[mix]["total"])
                    tie = min((other,mix), key=lambda m: rank(prices[m])[1:])
                    x = Choice(case,bands[case],cap,scope,limit,names,other,mix,cross,tie)
                    require(x.select(Q(1)) == expected[case, cap, scope, limit], "original choice")
                    result.append(x)
    return result


def measured(family):
    require(family in SUPPORTED, "suite")
    root = BASE/family
    return {r:data[0] for r,data in timings(read(root/"timings.csv"),len(read(root/"clock.csv"))).items()}


def training(samples, clocks):
    events = []
    for x in samples:
        if (x.scope,x.limit) != ("all","named"):
            continue
        for series, data in clocks.items():
            work = {m:data[x.case,m] for m in x.allowed}
            best = min(work.values())
            events.append(Event(x.cross, work[x.other]/best, work[x.mix]/best,
                                f"{x.case}/{x.cap_B}/{series}"))
    return events


def freeze(check):
    book = choices("book")
    events = training(book, measured("book"))
    require(len(events) == 26 * 2 * 2, "unexpected calibration size")
    worst, lo, hi, (a,b) = calibrate(events)
    price = interior(lo,hi)
    actual = max(e.mix_loss if e.cross>price else e.other_loss for e in events)
    require(actual <= worst, "failed certificate")
    out = dict(events=len(events), bound=str(worst), excess_pct=fmt(100*(worst-1)),
               lower=str(lo), upper="inf" if hi is None else str(hi), price=str(price),
               first=a.label, last=b.label, cross_first=str(a.cross), cross_last=str(b.cross),
               loss_other=str(a.other_loss), loss_mix=str(b.mix_loss))
    output(FOLDER/"calibration.csv",[out],check)
    grids = {"book": book, "hold": choices("hold")}
    for f, grid in grids.items():
        output(FOLDER/(f+"-choices.csv"),[x.record(price) for x in grid],check)
    print(len(events),"events, coefficient",price,"development worst excess",out["excess_pct"]+"%")
    return price,grids


def evaluate(samples, clocks, price):
    groups, detail = defaultdict(list), []
    for run, data in clocks.items():
        for x in samples:
            work = {m:data[x.case,m] for m in x.allowed}
            baseline = x.select(Q(1))
            revised = x.select(price)
            best, old = choose(baseline, x.allowed, work)
            _, new = choose(revised, x.allowed, work)
            detail.append(dict(metric=run, **x.record(price), first_best=best,
                               old_ratio=fmt(old), new_ratio=fmt(new), gain=fmt(old/new)))
            for band in ("all",x.band):
                groups[run,x.cap_B,x.scope,x.limit,band].append((old,new,baseline!=revised))
    table=[]
    for (r,c,s,l,b), rows in sorted(groups.items()):
        old, new, edits = zip(*rows)
        for label, ratios in (("before",old),("after",new)):
            table.append(dict(metric=r,cap_B=c,scope=s,limit=l,band=b,rule=label,
                              changed=sum(edits),improved=sum(a>b for a,b in zip(old,new)),
                              worsened=sum(a<b for a,b in zip(old,new)),**score(ratios)))
    return detail,table


def report(family,check):
    price, grids = freeze(True)
    cases, summary = evaluate(grids[family],measured(family),price)
    output(FOLDER/(family+"-ratios.csv"),cases,check)
    output(FOLDER/(family+"-scores.csv"),summary,check)
    print(family,len(cases),"paired decisions",len(summary),"summaries")


if __name__=="__main__":
    cli=ArgumentParser(description=__doc__)
    cli.add_argument("action",choices=("freeze",*SUPPORTED))
    cli.add_argument("--check",action="store_true")
    args=cli.parse_args()
    if args.action=="freeze":
        freeze(args.check)
    else:
        report(args.action,args.check)
