"""How many products justify preparation, with or without a CSR-sized limit?"""
import argparse
from collections import defaultdict
import csv
from statistics import median

from armprobe.panel_cost import intervals
from armprobe.product import HORIZONS
from armprobe.report import require
from chain_native import csv_text
import contest_common as cm
import contest_native as bench
import scan_common as sc


FOLDER = cm.RESULTS/"chain-reuse-intervals"
BASE = ("dense", "csr", "right-paired-8")
AT = tuple(sorted((set(HORIZONS) | {500}) - {0}))+(0,)  # zero denotes infinity


def value(price, n):
    left, fresh = price
    return left + n*fresh if n else fresh


def best(prices, n):
    return min(prices, key=lambda k: (value(prices[k], n), prices[k][1], k))


def segments(prices):
    """Validate each segment at both ends and the last at infinity."""
    out = list(intervals(prices))
    require(out and out[0][0] == 1 and out[-1][1] == 0, "missing endpoints")
    prev = None
    for lo, hi, method in out:
        require(prev is None or lo == prev[1]+1 and prices[method][1] < prices[prev[2]][1],
                "gap or slope order")
        require((not hi or lo <= hi) and best(prices, lo) == method, "wrong first point")
        if hi:
            require(best(prices, hi) == method, "wrong last point")
        else:
            require(prices[method][1] == min(p[1] for p in prices.values()), "wrong final slope")
        prev = lo, hi, method
    return out


def costs(rows, capped):
    limit = rows["csr"][2]
    return {k: row[:2] for k, row in rows.items() if not capped or row[2] <= limit}


def controls(prices, subset):
    return {k: prices[k] for k in subset if k in prices}


def read(study):
    refs = bench.archive(study)
    names = set(bench.names(study, False))
    require(set(BASE) <= names, "missing common baseline")
    data = defaultdict(dict)
    with (sc.folder(study)/"summary.csv").open() as f:
        for r in csv.DictReader(f):
            case, method = r["case"], r["method"]
            require(case in refs and method in names and method not in data[case], "wrong product")
            require(all(r[k] == str(refs[case][k]) for k in ("suite", "m", "k", "n", "inputs", "answer")),
                    "changed problem")
            left, fresh, size = (int(r[k]) for k in ("left_insns", "fresh_insns", "left_work_B"))
            require(left > 0 and fresh > 0 and left+fresh == int(r["first_insns"]) and
                    size == int(r["retained_B"])+int(r["work_B"]) >= 0, "inconsistent cost")
            data[case][method] = left, fresh, size
    require(data.keys() == refs.keys() and all(d.keys() == names for d in data.values()),
            "missing trial")
    return refs, data


def render(studies=tuple(bench.SEEDS)):
    rows, totals = [], []
    for study in studies:
        refs, data = read(study)
        for capped in (False, True):
            scope = "csr" if capped else "open"
            results = defaultdict(list)
            for name, ds in sorted(data.items()):
                prices = costs(ds, capped)
                parts = segments(prices)
                for lo, hi, method in parts:
                    left, fresh, size = ds[method]
                    rows.append(dict(study=study, suite=refs[name]["suite"], case=name,
                                     scope=scope, first=lo, last=hi or "inf", method=method,
                                     left_insns=left, fresh_insns=fresh, left_work_B=size, csr_B=ds["csr"][2]))
                for n in AT:
                    winner = next(k for lo, hi, k in parts if (not n and not hi) or
                                  (lo <= n and (not hi or n <= hi)))
                    best_cost = value(prices[winner], n)
                    require(best_cost == value(prices[best(prices, n)], n), "wrong interval")
                    for b in (2, 3):
                        base = min(value(p, n) for p in controls(prices, BASE[:b]).values())
                        require(best_cost <= base, "lost control")
                        results[n, b].append((base, best_cost))
            for (n, b), values in results.items():
                ratios = [a/c for a, c in values]
                totals.append(dict(study=study, scope=scope, products=n or "inf", controls=b,
                                   cases=len(values), improved=sum(a > c for a, c in values),
                                   at_least_5pct=sum(20*a >= 21*c for a, c in values),
                                   median_ratio=f"{median(ratios):.8f}", max_ratio=f"{max(ratios):.8f}"))
    return {"intervals.csv": csv_text(rows), "totals.csv": csv_text(totals)}


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--check", action="store_true")
    args = p.parse_args()
    if not args.check:
        FOLDER.mkdir(exist_ok=True)
    for name, data in render().items():
        path = FOLDER/name
        if args.check:
            require(path.read_text() == data, "changed intervals "+name)
        else:
            path.write_text(data)


if __name__ == "__main__":
    main()
