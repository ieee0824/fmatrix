"""Derive paired comparisons from the confirmation raw logs (no plotting)."""
import argparse
import csv
import math
from pathlib import Path
from statistics import median

from single import collect, pair_time, ratio_stats


SUITES = ("size", "large", "patterns", "thin", "left", "shuffled", "controls",
          "chess", "mnist", "prior", "portable", "repeat")


def rounded(v):
    if isinstance(v, float):
        return format(v, ".9g") if math.isfinite(v) else "inf"
    return v


def save(file, rows):
    rows = list(rows)
    if not rows:
        raise ValueError(f"empty table: {file}")
    with open(file, "w", newline="", encoding="utf8") as f:
        w = csv.DictWriter(f, list(rows[0]), lineterminator="\n")
        w.writeheader()
        for row in rows:
            w.writerow({k: rounded(v) for k, v in row.items()})


def crossover(setup, product, dense):
    """Smallest positive r with setup + r*product strictly below r*dense."""
    if dense <= product:
        return math.inf
    return math.floor(setup / (dense-product)) + 1


def select_row(suite, key, group, ref="blas"):
    meta = group[0, 0]
    run = ratio_stats(group, "select", ref)
    first = ratio_stats(group, "select-first", ref)
    values = range(run["pairs"])
    baseline = meta[ref]
    selected = meta["select"]
    dense_bytes = int(baseline["input_bytes"])
    compressed = int(selected["retained_bytes"])
    fallback = selected["route"] in ("blas", "go")
    has_setup = "setup" in meta
    counts = []
    if has_setup and not fallback:
        counts = [crossover(pair_time(group, i, "setup"),
                            pair_time(group, i, "select"),
                            pair_time(group, i, ref)) for i in values]
    if compressed >= dense_bytes and not fallback:
        raise ValueError("compressed product did not save space")
    if not fallback and selected["fp_exact"] != "true":
        raise ValueError("missing exactness certificate")
    if (not fallback and float(selected["max_abs"]) != 0 and
            not key[0].startswith("floatwalk")):
        raise ValueError("exact control incorrect")
    return dict(suite=suite, case=key[0], route=selected["route"], reference=ref,
                dense_ms=run["base_ms"], product_ms=run["time_ms"],
                setup_ms=(median(pair_time(group, i, "setup") for i in values)/1e6
                          if has_setup else ""),
                first_ms=first["time_ms"], speed=run["speed"], lo=run["min"],
                hi=run["max"], clean=run["clean"], speed_clean=run["speed_clean"],
                stable=run["stable"], speed_stable=run["speed_stable"],
                verdict="fallback" if fallback else run["verdict"],
                first_speed=first["speed"], first_lo=first["min"], first_hi=first["max"],
                first_clean=first["clean"], first_clean_speed=first["speed_clean"],
                first_verdict=first["verdict"],
                reuse_median=(median(counts) if counts else ""),
                reuse_all=(max(counts) if counts else ""),
                dense_bytes=dense_bytes, packed_bytes=selected["input_bytes"],
                retained_bytes=compressed, saved_percent=100*(1-compressed/dense_bytes),
                scratch_bytes=selected["scratch_bytes"], products=selected["products"],
                dense_products=baseline["products"], max_abs=selected["max_abs"],
                max_scaled=selected["max_scaled"])


def comparisons(suite, key, group):
    methods = group[0, 0]
    targets = [("select", ["one", "rle", "go", "gonum", "blocked", "csr", "patch",
                           "spmm", "signs", "pair8", "csr8", "chain", "gemv","runs"]),
               ("select-first", ["left-first", "rle-first", "gemv","blas-call"]),
               ("blas-call", ["blas"]),
               ("weighted", ["storage", "direct", "storage-dense", "blas", "go", "csr", "spmm", "csr8", "signs"]),
               ("weighted-first", ["storage-first", "blas"]),
               ("weighted-cert", ["blas", "weighted-first"]),
               ("state", ["storage", "direct", "weighted", "state-dense", "select", "blas", "rle", "one", "patch", "pair8", "signs"]),
               ("state-first", ["storage-first", "weighted-first", "blas", "select-first"]),
               ("state-cert", ["blas", "state-first"]),
               ("path-first", ["blas", "weighted-first", "storage-first", "select-first", "left-first", "state-first", "path-hybrid-first"]),
               ("path-hybrid-first", ["blas", "state-first"]),
               ("sum-sweep", ["sum", "sum-left", "blas"]),
               ("changes", ["events", "one"]),
               ("changes-first", ["events", "select-first"]),
               ("merge", ["runs", "rle", "one", "blas"]),
               ("merged-changes", ["changes", "rle", "one", "events", "blas"]),
               ("merged-changes-first", ["events", "changes-first"]),
               ("one", ["runs", "blas"])]
    for name, bases in targets:
        if name not in methods:
            continue
        for base in bases:
            if base not in methods:
                continue
            yield dict(suite=suite, case=key[0], **ratio_stats(group, name, base))


def audit(suite, key, group):
    r = [x for record in group.values() for x in record.values()]
    wall = [int(x["wall_ns"]) for x in r]
    screen = lambda v: sum(not 0.9 <= x <= 1.1 for x in v)
    process = [int(x["cpu_ns"])/t for x,t in zip(r,wall)]
    thread = [int(x["thread_ns"])/t for x,t in zip(r,wall)]
    drift = [max(int(x["pre_ns"]),int(x["post_ns"])) /
             min(int(x["pre_ns"]),int(x["post_ns"])) for x in r]
    return dict(suite=suite, case=key[0], samples=len(r), elapsed_ms=sum(wall)/1e6,
                process_med=median(process), thread_med=median(thread),
                cpu_flags=screen(process), thread_flags=screen(thread),
                drift_flags=sum(x>1.10 for x in drift))


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("directory", type=Path)
    ap.add_argument("--seed", default="20261223")
    ap.add_argument("--suites", default=",".join(SUITES))
    args = ap.parse_args()
    directory = args.directory
    choices, ratios, health = [], [], []
    for s in args.suites.split(","):
        with open(directory / (s+".csv"), newline="", encoding="utf8") as f:
            groups = collect(csv.DictReader(f))
        for key, group in groups.items():
            if key[1] != args.seed or len(group) < 16:
                raise ValueError("unexpected confirmation run")
            if "select" in group[0, 0]:
                choices.append(select_row(s, key, group))
            ratios.extend(comparisons(s, key, group))
            health.append(audit(s,key,group))
    if choices:
        save(directory/"selection.csv", choices)
    save(directory/"paired.csv", ratios)
    save(directory/"audit.csv", health)


if __name__ == "__main__":
    main()
