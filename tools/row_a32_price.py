"""Count the variable A32 instruction terms of the binary suffix kernels.

The wrapper constant depends on the guest. It is irrelevant to a minimum
over partitions in one fixed wrapper, but included when auditing old traces.
"""
from argparse import ArgumentParser
from pathlib import Path

from armprobe.report import require
from row_compact import read

ROOT = Path(__file__).resolve().parents[1]/"results"/"row-order"
# Case-independent intercepts found on the existing instruction traces.
HISTORICAL = {"suffixes":(208,120), "peel":(208,120), "votes":(250,336), "hot":(274,104)}


def table(width, q):
    """Bit width before byte padding, number of actual dictionary entries."""
    d = (width+7)//8
    require(1 <= d <= 16 and 1 <= q <= 256, "key shape")
    if d <= 3:
        return 419*d+(92 if d == 2 else 91)+(12*d+1)*q
    return 419*d+92+(15*d+6)*q


def dispatch(groups):
    require(1 <= groups <= 16, "group count")
    if groups == 16:
        return 25
    if groups == 8:
        return 27
    return int(groups > 8) + 2*min(6, groups % 8)


def predict(m, widths, sizes, adds=0, subs=0):
    g = len(widths)
    scan = (10+6*g)*m + dispatch(g)
    build = sum(table(w, q) for w,q in zip(widths, sizes, strict=True))
    fixes = 13*adds+17*subs+65*bool(adds+subs)
    return scan + build + fixes


def split(row, name):
    return list(map(int, row[name].split()))


def audit(family):
    offset, size = HISTORICAL[family]
    path = ROOT/family
    counts = {(r["case"],r["method"]):r for r in read(path/"arm"/"counts.csv")
              if r["phase"]=="full"}
    plans = read(path/"plans.csv")
    seen, groups, lengths = set(), set(), set()
    corrections = 0
    for plan in plans:
        key = (plan["case"], plan["method"])
        require(key not in seen, "duplicate")
        seen.add(key)
        r = counts[key]
        m = int(r["m"])
        if family == "hot":
            widths = [j-i for i,j in zip(split(plan,"start"), split(plan,"end"), strict=True)]
            sizes = split(plan,"q")
            pos,neg = (sum(split(plan,k)) for k in ("positive","negative"))
        else:
            widths, sizes = split(plan,"widths"), split(plan,"sizes")
            require(m == int(plan["m"]), "rows")
            pos,neg = ((sum(split(plan,k)) for k in ("adds","subs"))
                       if family=="votes" else (0,0))
        g = len(widths)
        require(g == int(plan.get("parts",plan.get("groups"))), "groups")
        groups.add(g)
        lengths.update((w+7)//8 for w in widths)
        corrections += int(pos+neg>0)
        prediction = predict(m, widths, sizes, pos, neg)+offset
        require(prediction==int(r["insns"]), f"{family} {key} {prediction} vs {r['insns']}")
    require(len(plans)==size, "coverage")
    print(family, len(plans), "including repairs", corrections, "max error 0")
    return groups,lengths


if __name__ == "__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--check",action="store_true",required=True)
    cli.parse_args()
    groups, lengths = set(),set()
    for family in HISTORICAL:
        g,d = audit(family)
        groups |= g
        lengths |= d
    print("groups",sorted(groups),"padded bytes",sorted(lengths))
