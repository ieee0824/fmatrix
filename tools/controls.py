"""Compare on-board reference runs before and after a long size sweep.

Example: python3 tools/controls.py results/pi-v14-ref-before.csv \
    results/pi-v14-xl.csv results/pi-v14-ref-after.csv
"""
import argparse
from collections import defaultdict
import csv
from datetime import datetime
from pathlib import Path
from statistics import median

from pick_strip import calibrate


def records(path):
    with path.open() as f:
        return list(csv.DictReader(f))


def at(row):
    return datetime.fromisoformat(row["utc"].replace("Z", "+00:00"))


def control(rows):
    keys = ("kind", "m", "k", "n", "method", "crc", "reps", "version", "request_bytes")
    if len(rows) != 7 or [int(r["round"]) for r in rows] != list(range(-1, 6)):
        raise ValueError("reference warmup or trial count")
    if len({tuple(r[k] for k in keys) for r in rows}) != 1:
        raise ValueError("reference input changed")
    warmup, *timed = rows
    if (warmup["kind"] != "random" or warmup["method"] != "packed" or
            any(int(warmup[k]) != 128 for k in ("m", "k", "n"))):
        raise ValueError("expected packed 128 reference")
    if any(r["overflow"] != "0" or float(r["max_error"]) > 2e-5 for r in timed):
        raise ValueError("invalid reference counters or result")
    identity = tuple(warmup[k] for k in keys)
    cpu = {(r["midr"], r["cache_type"]) for r in timed}
    if len(cpu) != 1:
        raise ValueError("mixed CPU")
    values = [median(int(r[k])/int(r["reps"]) for r in timed)
              for k in ("device_us", "cycles", "l1d_miss")]
    values.append(median(int(r["cycles"])/int(r["device_us"]) for r in timed))
    return (identity, cpu), values


def sweep_methods(version, calibration=None):
    methods = ("stripe", "packed", "literal-fused", "fused")
    if version >= 18:
        methods += ("literal-row16", "row16")
    if version == 24:
        methods += ("scalar4", "vector4")
    if version == 25:
        methods += (calibrate(calibration)[0][0],)
    if version > 25:
        raise ValueError("unknown sweep version")
    return methods


def report(before, trials, after, calibration=None):
    ref, start = control(before)
    other, end = control(after)
    if ref != other or not at(before[-1]) < at(trials[0]) <= at(trials[-1]) < at(after[0]):
        raise ValueError("reference mismatch or time window")
    version = before[0]["version"]
    methods = set(sweep_methods(int(version), calibration))
    groups = defaultdict(list)
    seen = set()
    for r in trials:
        if (r["version"] != version or r["seed"] != "271" or r["span"] != "64" or
                r["vocab"] != "8" or not at(before[-1]) < at(r) < at(after[0])):
            raise ValueError("wrong series or unbracketed trial")
        if int(version) >= 24 and (r["midr"], r["cache_type"]) not in ref[1]:
            raise ValueError("reference and sweep CPUs differ")
        key = (int(r["n"]), int(r["round"]))
        seen.add(key[0])
        if int(r["order"]) != len(groups[key]):
            raise ValueError("not in reported order")
        groups[key].append(r["method"])
    if seen != {2048, 4096} or len(groups) != 12:
        raise ValueError("incomplete sweep")
    for n in seen:
        for i in range(6):
            current = groups[n, i]
            if len(current) != len(methods) or set(current) != methods:
                raise ValueError("wrong methods or incomplete round")
            if i % 2 and current != groups[n, i-1][::-1]:
                raise ValueError("order not reversed")
    print(f"app={version} input_crc={before[0]['crc']} midr={before[1]['midr']} "
          f"trials={len(trials)} reversed_pairs={len(groups)//2}")
    print(f"before={before[-1]['utc']} after={after[0]['utc']}")
    for label, x, y in zip(("time_us", "cycles", "l1d_misses", "cycles_per_us"), start, end):
        print(f"{label} before={x:.3f} after={y:.3f} change={100*(y/x-1):+.4f}%")
    print("n method first_us_min first_us_median first_us_max max_over_min_minus_one")
    for n in sorted(seen):
        for method in sorted(methods):
            us = [int(r["encode_us"])+int(r["multiply_us"]) for r in trials
                  if int(r["n"]) == n and r["method"] == method]
            print(f"{n} {method} {min(us)} {median(us):.1f} {max(us)} "
                  f"{100*(max(us)/min(us)-1):.5f}%")


if __name__ == "__main__":
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--calibration", type=Path)
    for name in ("before", "trials", "after"):
        p.add_argument(name, type=Path)
    args = p.parse_args()
    report(records(args.before), records(args.trials), records(args.after), args.calibration)
