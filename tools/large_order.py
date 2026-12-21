"""Post-hoc order sensitivity for the full v25 size sweep."""
import argparse
import csv
from math import sqrt
from pathlib import Path
from statistics import median
import sys

from large_profile import SIZES, DENSE, cycle, duration, records, sweep_methods, validate


def ratios(pairs):
    if len(pairs) != 6:
        raise ValueError("need all six rounds")
    early = [int(a["order"]) < int(b["order"]) for a, b in pairs]
    if any(early[i] == early[i+1] for i in (0, 2, 4)):
        raise ValueError("missing reversed order")
    times = [duration(a)/duration(b) for a, b in pairs]
    clocks = [cycle(a)/cycle(b) for a, b in pairs if cycle(a) and cycle(b)]
    balanced = [sqrt(times[i]*times[i+1]) for i in (0, 2, 4)]
    first, last = [median(t for t, flag in zip(times, early) if flag == before)
                   for before in (True, False)]
    values = (median(times), first, last, median(balanced), min(balanced), max(balanced))
    return (sum(t > 1 for t in times), *(f"{v:.6f}" for v in values),
            len(clocks), f"{median(clocks):.6f}" if clocks else "")


def report(prefix):
    files = [Path(f"{prefix}-{suffix}.csv") for suffix in ("size25", "xl25")]
    rows = [r for path in files for r in records(path)]
    methods = sweep_methods(25, Path(f"{prefix}-strips.csv"))
    groups = validate(rows, SIZES, methods, 6)
    for n in SIZES:
        runs = [{r["method"]: r for r in groups[n, i]} for i in range(6)]
        dense = min((v for v in DENSE if v in methods),
                    key=lambda v: median(duration(row[v]) for row in runs))
        for base in (dense, "literal-row16", "fused"):
            pairs = [(row[base], row["row16"]) for row in runs]
            yield (n, base, "row16", *ratios(pairs))


if __name__ == "__main__":
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("prefix")
    w = csv.writer(sys.stdout, lineterminator="\n")
    w.writerow(("n","base","candidate","wins","paired_ratio","base_first","base_last",
                "balanced_ratio","balanced_min","balanced_max","cycle_pairs","cycle_ratio"))
    w.writerows(report(p.parse_args().prefix))
