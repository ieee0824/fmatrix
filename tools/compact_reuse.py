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
import row_order
import scan_common

MODE = "row-compact"


def crossover(extra, saving):
    # First positive integer n with n*saving strictly greater than extra.
    if saving <= 0:
        return "none"
    return max(1, floor(extra/saving)+1)


def model(blocks, reference, free, method):
    setup = method if method in ("compact", "spread", "quota5", "quota6") else "overlap"
    if method in ("matched", "match-cols", "match-one"):
        setup = "matched"
    both = [method, reference, "setup-"+setup]
    if not free:
        both.append("setup-"+{"direct16": "direct8", "match-one": "matched"}.get(reference, reference))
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


def analyze(folder, mode):
    refs = bench.archive(mode)
    methods = {MODE: ("compact",), "row-spread": ("compact", "spread", "overlap", "transposed", "narrow"),
               "row-match": ("matched", "match-cols", "match-one"), "row-quota": ("quota5", "quota6")}[mode]
    with (folder/"paired.csv").open() as f:
        decisions = {(r["case"], r["method"], r["reference"]):r["decision"] for r in csv.DictReader(f)}
    runs = [native.load(p, refs, mode) for p in (folder, folder/"repeat")]
    for method in methods:
        yield from one_method(method, refs, runs, decisions, mode)


def one_method(method, refs, runs, decisions, mode):
    baselines = [("direct8", False), ("direct8", True), ("dense", False)]
    if mode == "row-quota":
        baselines += [("direct16", False), ("direct16", True), ("match-one", False)]
    for name in sorted(refs):
        for ref, free in baselines:
            estimates = [model(run[name], ref, free, method) for run in runs]
            decision = decisions[name, method, ref]
            if mode not in ("row-match", "row-quota") and refs[name]["Kind"] == "direct" and ref == "direct8":
                verdict = "same-kernel"
            elif not all(x["enough"] for x in estimates):
                verdict = "insufficient"
            elif decision == "faster" and all(isinstance(x[k], int) for x in estimates for k in ("first","stable")):
                verdict = "estimate"
            elif decision == "slower" and all(x[k] == "none" for x in estimates for k in ("first","stable")):
                verdict = "no-long-run"
            else:
                verdict = "unresolved"
            label = {"method":method} if mode != MODE else {}
            yield dict(**label, case=name, reference=ref, free=int(free), product=decision, result=verdict,
                       **{k+str(n):v for n, x in enumerate(estimates,1) for k, v in x.items()})


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--mode", choices=(MODE, "row-spread", "row-match", "row-quota"), default=MODE)
    parser.add_argument("--dir", type=Path)
    parser.add_argument("--check", action="store_true")
    args = parser.parse_args()
    require(crossover(10, 2)==6 and crossover(-2, 3)==1 and crossover(1, -1)=="none", "thresholds")
    folder = args.dir or scan_common.folder(args.mode, True)
    row_order.output(folder/"reuse.csv", analyze(folder, args.mode), args.check)


if __name__ == "__main__":
    main()
