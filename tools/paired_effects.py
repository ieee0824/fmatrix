"""Direct v27 comparisons. Use all six rounds, then check both orders."""
import argparse
from collections import defaultdict
import csv
from math import sqrt
from pathlib import Path
from statistics import median
import sys

from candidates import CASES, CODED, VFP, check, match_plan, paths
from controls import records

# Each pair changes a specific implementation choice. Freeze these before
# acquiring device measurements, independently of which method wins.
RELATIONS = (
    ("packed", VFP),
    (VFP, "panel4"),
    (VFP, CODED),
    ("vector4-w32-24", CODED),
    ("adaptive24", CODED),
    (CODED, "panel4-24"),
    ("panel4", "panel4-24"),
    ("patch", "patch16"),
    ("patch16", "patch16-combined"),
    ("row16", "patch16"),
    ("row16-combined", "patch16-combined"),
    ("dsp-slab", "patch16-combined"),
    ("pair8", "pair8-match"),
    ("pair8-2x2", "pair8-match-2x2"),
    ("pair8", "pair8-2x2"),
    ("pair8-match", "pair8-match-2x2"),
    ("affine8-slab", "pair8-match-2x2"),
    ("csr8", "pair8-match-2x2"),
)


def effects(name, rows):
    groups = defaultdict(dict)
    for row in rows:
        j = int(row["round"])
        if j == -1:
            continue
        key = tuple(int(row[k]) for k in ("m", "k", "n"))
        item = j, row["method"]
        if j not in range(6) or item in groups[key] or row["method"] not in CASES[name][3]:
            raise ValueError("duplicate or unexpected entry")
        groups[key][item] = row
    for (m,k,n), data in groups.items():
        methods = CASES[name][3]
        if len(data) != 6*len(methods):
            raise ValueError("incomplete paired sample")
        for a,b in RELATIONS:
            if a not in methods or b not in methods:
                continue
            pairs = [(data[j,a], data[j,b]) for j in range(6)]
            before = [int(x["order"]) < int(y["order"]) for x,y in pairs]
            if any(before[j] == before[j+1] for j in (0,2,4)):
                raise ValueError("expected forward and reversed orders")
            def ratios(field, adjust=0):
                return [(int(x[field])-adjust)/(int(y[field])-adjust) for x,y in pairs]
            times = ratios("device_us")
            # The geometric mean of the forward and reverse ratios removes
            # a common multiplicative early/late effect within these rounds.
            balanced = [sqrt(times[j]*times[j+1]) for j in (0,2,4)]
            first, last = [[x for x,v in zip(times,before) if v == f] for f in (True,False)]
            metrics = (median(times), min(times), max(times), median(first), median(last),
                       median(balanced), min(balanced), max(balanced), median(ratios("cycles")),
                       median(ratios("request_bytes",24)), median(ratios("l1d_access")))
            misses = [int(y["l1d_miss"])-int(x["l1d_miss"]) for x,y in pairs]
            yield (name,m,k,n,a,b,*(f"{v:.6f}" for v in metrics),median(misses))


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("prefix")
    args = p.parse_args()
    plan = records(Path("results/v27-inputs.csv"))
    writer = csv.writer(sys.stdout,lineterminator="\n")
    writer.writerow(("case","m","k","n","base","candidate","ratio","min_ratio","max_ratio",
                     "base_first","base_last","balanced_ratio","balanced_min","balanced_max",
                     "cycle_ratio","payload_ratio","access_ratio","candidate_minus_base_misses"))
    for name in CASES:
        path, log = paths(args.prefix,name)
        rows = records(path)
        match_plan(name,rows,plan)
        list(check(name,rows,log.read_text()))
        writer.writerows(effects(name,rows))


if __name__ == "__main__":
    main()
