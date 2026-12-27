"""Separate the price guarantee from changes in ARM1176 guest work."""
from argparse import ArgumentParser
from statistics import median

from armprobe.report import require
from row_compact import read
from row_order import output
import row_fence as family


def groups(ref):
    yield "all"
    if ref["suite"] == "challenge":
        yield "challenge"
    else:
        yield "original"
        if ref["suite"] == "public":
            yield "public"


def subsets(refs):
    for group in ("all","original","public","challenge"):
        yield "roster",group,[r for r in refs.values() if group in groups(r)]
    for route in ("steps","links","suffix"):
        yield "fence",route,[r for r in refs.values() if r["fence"]["path"] == route]


def sizes(refs):
    for axis, group, cases in subsets(refs):
        for method in ("probe8","steps","fence8","fence"):
            def gap(r):
                return int(r[method]["left_B"])-int(r["price2"]["left_B"])

            def certified(r):
                p = r[method]
                return p["left_B"] == p["lower_B"] and p["adds"] == p["lower_adds"]

            require(all(gap(r) >= 0 and (not certified(r) or gap(r) == 0) for r in cases),"cost order")
            yield dict(axis=axis, group=group, method=method, cases=len(cases),
                       larger=sum(gap(r)>0 for r in cases), excess_B=sum(gap(r) for r in cases),
                       proven=sum(certified(r) for r in cases),
                       inspected=sum(int(r[method]["inspected"]) for r in cases),
                       tests=sum(int(r[method].get("tests",0)) for r in cases))


def counters(refs):
    records=read(family.ROOT/"arm"/"counts.csv")
    raw={(r["case"],r["phase"],r["method"]):r for r in records}
    cases={n:refs[n] for n in {r["case"] for r in records}}
    require(len(cases)==26 and len(raw)==len(records)==2*26*len(family.NAMES),"guest roster")
    for axis,group,items in subsets(cases):
        for a,b in (("fence","price2"),("fence8","probe8"),("steps","price2"),("fence","steps")):
            def ratios(phase, key, num, den):
                return [int(raw[r["case"],phase,num][key])/int(raw[r["case"],phase,den][key]) for r in items]
            prep=ratios("setup","insns",b,a)
            full=ratios("full","insns",b,a)
            alloc=ratios("setup","allocated_B",a,b)
            yield dict(axis=axis,group=group,method=a,reference=b,cases=len(items),
                       setup_ratio=f"{median(prep):.8f}",setup_fewer=sum(v>1 for v in prep),
                       setup_more=sum(v<1 for v in prep),allocation_ratio=f"{median(alloc):.8f}",
                       full_ratio=f"{median(full):.8f}",full_fewer=sum(v>1 for v in full),
                       full_more=sum(v<1 for v in full))


if __name__=="__main__":
    ap=ArgumentParser(description=__doc__)
    ap.add_argument("--check",action="store_true")
    args=ap.parse_args()
    data=family.archive()
    output(family.ROOT/"routes.csv",sizes(data),args.check)
    output(family.ROOT/"arm"/"routes.csv",counters(data),args.check)
