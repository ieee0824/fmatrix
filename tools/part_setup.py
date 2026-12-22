"""Audit setup and repeated products timed within the same permutations."""
import argparse
import csv
import math
from pathlib import Path
import re
from statistics import median

from residual_report import audit, save
from single import collect, flags, pair_time, probes, ratio_stats


METHODS = ("std32,std512,best32,best512,peak,fit,match32,match512,tight32,tight512,"
           "read-fit,read-match32,read-tight32")
REFS = {"match32": "std32", "match512": "std512",
        "tight32": "best32", "tight512": "best512",
        "fit": "best512", "peak": "std512",
        "read-fit": "best512", "read-match32": "std32", "read-tight32": "best32"}


def crossing(setup, hot, setup_ref, hot_ref):
    """Smallest r>=1 such that the linear cost is lower for ALL n>=r."""
    if hot == hot_ref:
        return 1 if setup < setup_ref else math.inf
    if hot > hot_ref:
        return math.inf
    return max(1, math.floor((setup - setup_ref)/(hot_ref-hot)) + 1)


def check(case, group):
    spec = re.fullmatch(r"[a-z0-9]+-(\d+)x(\d+)@(\d+)", case)
    m, k, rights = map(int, spec.groups())
    methods = METHODS.split(",")
    first = group[0, 0]
    if set(first) != set(methods+["apply-"+x for x in methods]):
        raise ValueError("incomplete set of operations")
    for batch in group.values():
        for name in methods:
            a, b = batch[name], batch["apply-"+name]
            n = int(a["segments"])
            size = m*k//2 + 32*n
            src = size+20 if name.startswith("read-") else 4*m*k
            if not (m//8 <= n <= m//8*(k//16) and 0 <= float(a["relative_w"]) < math.inf):
                raise ValueError("invalid operator")
            if a["phase"] != "build" or b["phase"] != "apply":
                raise ValueError("invalid operation type")
            if int(a["input_bytes"]) != src or int(a["retained_bytes"]) != size:
                raise ValueError("incorrect preparation sizes")
            if int(b["input_bytes"]) != size+k or int(b["retained_bytes"]) != size+k*rights:
                raise ValueError("incorrect product sizes")
            if int(a["reps"]) != 1 or int(a["cycles"]) != 1 or int(b["reps"]) != rights*int(b["cycles"]):
                raise ValueError("incorrect repetition count")
            if int(b["alloc_once"]) != 0 or int(a["alloc_once"]) < size:
                raise ValueError("incorrect allocation")
            for row in (a, b):
                if int(row["rights"]) != rights or float(row["max_abs"]) or float(row["max_scaled"]):
                    raise ValueError("incorrect result")
                if row["alloc_once"] != first[row["method"]]["alloc_once"]:
                    raise ValueError("allocation changed")
                ref = first[name.removeprefix("read-")]
                if any(row[k] != ref[k] for k in ("segments", "relative_w")):
                    raise ValueError("read and offline plans disagree")
            if name in REFS:
                ref = first[REFS[name]]
                if n > int(ref["segments"]) or float(a["relative_w"]) > 1.000000000001*float(ref["relative_w"]):
                    raise ValueError("matched control dominates plan")


def compare(key, group, name, ref):
    build = ratio_stats(group, name, ref)
    apply = ratio_stats(group, "apply-"+name, "apply-"+ref)
    observed = group[0, 0][name]
    all_counts, clean, stable = [], [], []
    center = median(x for v in group.values() for r in v.values() for x in probes(r))
    # Stored operators must even pay the file decoder when the reader
    # is compared with an already prepared (free to load) competitor.
    read = name.startswith("read-")
    names = [name, "apply-"+name, "apply-"+ref]
    if not read:
        names.append(ref)
    for i in range(apply["pairs"]):
        cost = lambda key: pair_time(group, i, key)
        n = crossing(cost(name), cost("apply-"+name),
                     0 if read else cost(ref), cost("apply-"+ref))
        all_counts.append(n)
        records = [group[i, d][v] for d in (0, 1) for v in names]
        if any(any(flags(row)) for row in records):
            continue
        clean.append(n)
        if any(int(r["thread_ns"]) > 0 and not 0.90 <= int(r["thread_ns"])/int(r["wall_ns"]) <= 1.10
               for r in records):
            continue
        if all(center/1.10 <= x <= center*1.10 for r in records for x in probes(r)):
            stable.append(n)
    return dict(case=key[0], method=name, reference=ref, pairs=apply["pairs"],
                setup_ms=build["time_ms"], reference_setup_ms=0 if read else build["base_ms"],
                product_us=apply["time_ms"]*1000, reference_us=apply["base_ms"]*1000,
                speed=apply["speed"], verdict=apply["verdict"],
                reuse_median=median(all_counts), reuse_all=max(all_counts),
                finite=sum(map(math.isfinite, all_counts)),
                clean=len(clean), clean_median=median(clean) if clean else "",
                stable=len(stable), stable_median=median(stable) if stable else "",
                input_bytes=observed["input_bytes"], retained_bytes=observed["retained_bytes"],
                alloc_once=observed["alloc_once"], relative_w=observed["relative_w"])


def summarize(folder):
    with (folder/"raw.csv").open(newline="", encoding="utf8") as f:
        groups = collect(csv.DictReader(f))
    health, ratios, detail = [], [], []
    for key, group in groups.items():
        check(key[0], group)
        health.append(audit("prepare", key, group))
        for name in METHODS.split(","):
            a, b = name, "apply-"+name
            x = group[0, 0][name]
            setup = ratio_stats(group, a, "std32")
            product = ratio_stats(group, b, "apply-std32")
            detail.append(dict(case=key[0], method=name, pairs=product["pairs"],
                               setup_ms=setup["time_ms"], setup_clean=setup["clean"],
                               hot_us=product["time_ms"]*1000, hot_clean=product["clean"],
                               input_bytes=x["input_bytes"], alloc_once=x["alloc_once"],
                               bytes=x["retained_bytes"], segments=x["segments"],
                               relative_w=x["relative_w"]))
        for name, ref in REFS.items():
            ratios.append(compare(key, group, name, ref))
    save(folder/"audit.csv", health)
    save(folder/"detail.csv", detail)
    save(folder/"reuse.csv", ratios)


if __name__ == "__main__":
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("directory", type=Path)
    summarize(ap.parse_args().directory)
