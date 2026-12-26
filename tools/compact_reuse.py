"""Estimate reuse from setup and multiplication batches, keeping both runs."""
import argparse
import csv
from math import floor, sqrt
from pathlib import Path
from statistics import median

from armprobe.report import require
from chain_native_report import admissible, ns
import contest_native as bench
import contest_native_report as native
import row_compact
import row_order
import scan_common

MODE = "row-compact"


def crossover(extra, saving):
    # First positive integer n with n*saving strictly greater than extra.
    if saving <= 0:
        return "none"
    return max(1, floor(extra/saving)+1)


def model(blocks, reference, free):
    both = ["compact", reference, "setup-compact"]
    if not free:
        both.append("setup-"+reference)
    all_values, valid = [], []
    visited = set()
    for w, block in enumerate(blocks):
        for i in range(bench.PAIRS):
            sample = [block[i, j][method] for method in both for j in (0, 1)]
            values = [sqrt(ns(sample[j])*ns(sample[j+1])) for j in range(0, len(sample), 2)]
            if free:
                values.append(0.0)
            all_values.append(values)
            if admissible(sample, 5, 10):
                valid.append(values)
                visited.add(w)

    def prices(values):
        c, r, pc, pr = map(median, zip(*values, strict=True))
        return pc-pr, r-c
    extra, saving = prices(all_values)
    enough = len(valid) >= 12 and len(visited) == 4
    stable = crossover(*prices(valid)) if enough else "NA"
    return dict(extra_ns=f"{extra:.3f}", saving_ns=f"{saving:.3f}", first=crossover(extra, saving),
                passed=len(valid), windows=len(visited), enough=int(enough), stable=stable)


def analyze(folder):
    refs = row_compact.archive()
    with (folder/"paired.csv").open() as f:
        decisions = {(r["case"], r["reference"]):r["decision"] for r in csv.DictReader(f) if r["method"] == "compact"}
    runs = [native.load(p, refs, MODE) for p in (folder, folder/"repeat")]
    for name in sorted(refs):
        for ref, free in (("direct8", False), ("direct8", True), ("dense", False)):
            estimates = [model(run[name], ref, free) for run in runs]
            decision = decisions[name, ref]
            if refs[name]["Kind"] == "direct" and ref == "direct8":
                verdict = "same-kernel"
            elif not all(x["enough"] for x in estimates):
                verdict = "insufficient"
            elif decision == "faster" and all(isinstance(x[k], int) for x in estimates for k in ("first","stable")):
                verdict = "estimate"
            elif decision == "slower" and all(x[k] == "none" for x in estimates for k in ("first","stable")):
                verdict = "no-long-run"
            else:
                verdict = "unresolved"
            yield dict(case=name, reference=ref, free=int(free), product=decision, result=verdict,
                       **{k+str(n):v for n, x in enumerate(estimates,1) for k, v in x.items()})


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--dir", type=Path, default=scan_common.folder(MODE, True))
    parser.add_argument("--check", action="store_true")
    args = parser.parse_args()
    require(crossover(10, 2)==6 and crossover(-2, 3)==1 and crossover(1, -1)=="none", "thresholds")
    row_order.output(args.dir/"reuse.csv", analyze(args.dir), args.check)


if __name__ == "__main__":
    main()
