"""Check complete rotating pools and compare per-query and preparation costs."""
import argparse
import csv
from pathlib import Path
from statistics import median

from single import collect, pair_time, ratio_stats
from residual_report import audit, crossover, save


def check(rows):
    for r in rows:
        pool = int(r["rights"])
        prep = r["method"].startswith("prepare-")
        if not r["case"].endswith("@"+str(pool)) or pool < 1:
            raise ValueError("wrong pool identity")
        if int(r["reps"]) != int(r["cycles"]) * (1 if prep else pool):
            raise ValueError("partial cycle")
        if r["method"] not in ("blas", "blas-call", "gemv", "go") and r["fp_exact"] != "true":
            raise ValueError("missing domain proof")
        if float(r["max_abs"]) != 0 or float(r["max_scaled"]) != 0:
            raise ValueError("output mismatch")


def report(suite, key, group):
    methods = group[0, 0]
    # Include both dense routines even when the vector and matrix
    # interfaces happen to select identical kernels.
    refs = ("blas", "gemv", "spmm")
    comparisons = {
        "one": (*refs, "one-wide"),
        "state": (*refs, "state-wide", "one"),
        "one-checked": (*refs, "one"),
        "state-checked": (*refs, "state", "one-checked"),
        "one-total": (*refs, "one"),
        "state-total": (*refs, "state", "one-total"),
        "one-total-checked": (*refs, "one-total"),
        "state-total-checked": (*refs, "state-total", "one-total-checked"),
        "blas-call": ("blas",),
        "spmm": ("blas", "gemv", "spmm-wide"),
        "gemv": ("blas",),
    }
    for name, bases in comparisons.items():
        if name not in methods:
            continue
        for base in bases:
            if base not in methods:
                continue
            stats = ratio_stats(group, name, base)
            prep = "prepare-" + name.split("-")[0]
            setup, typical, worst = "", "", ""
            if prep in methods and "-total" not in name and base in ("blas", "gemv"):
                count = range(stats["pairs"])
                init = [pair_time(group, i, prep) for i in count]
                costs = [crossover(init[i], pair_time(group, i, name),
                                   pair_time(group, i, base)) for i in count]
                setup, typical, worst = median(init)/1e6, median(costs), max(costs)
            yield dict(suite=suite, case=key[0], **stats, setup_ms=setup,
                       reuse_median=typical, reuse_all=worst)


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("directory", type=Path)
    ap.add_argument("--seed", default="20261226")
    ap.add_argument("--suites", default="vector,narrow,width,rect,control,large,repeat")
    args = ap.parse_args()
    ratios, health = [], []
    for s in args.suites.split(","):
        with (args.directory/(s+".csv")).open(newline="", encoding="utf8") as f:
            rows = list(csv.DictReader(f))
        check(rows)
        for key, group in collect(rows).items():
            if key[1] != args.seed or len(group) < 20:
                raise ValueError("unexpected confirmation run")
            ratios.extend(report(s, key, group))
            health.append(audit(s,key,group))
    save(args.directory/"paired.csv", ratios)
    save(args.directory/"audit.csv", health)


if __name__ == "__main__":
    main()
