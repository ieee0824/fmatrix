"""Audit large trials with PMU segments. Use the same baseline as cmd/report.

Each timing covers encoding plus multiplication. A counter overflow
invalidates only the affected event. The measured time is always retained.
"""
import argparse
from collections import defaultdict
import csv
from pathlib import Path
from statistics import median
import sys

from controls import records, at, sweep_methods
from layout_check import layout


DENSE = ("vfp", "stripe", "packed", "scalar4", "vector4", "vector4-w16", "vector4-w32", "vector4-w64", "vector4-w32h16", "vector4-w32h128", "scalar4-w32")
SIZES = (8, 16, 20, 24, 28, 32, 36, 40, 48, 64, 96, 128, 192, 256, 384, 512, 768,
         1024, 2048, 4096)
PILOT = ("packed", "vector4", "row16")
COLUMNS = ("n", "method", "base", "rounds", "segments", "first_us", "min_us", "max_us",
           "paired_ratio", "min_ratio", "max_ratio", "cycle_pairs", "paired_cycle_ratio",
           "matched_clock_pairs", "matched_clock_ratio", "cycles", "mhz", "min_mhz", "max_mhz",
           "access_samples", "l1d_access", "miss_samples", "l1d_miss", "l1d_miss_percent",
           "encode_us", "multiply_us", "left_bytes", "right_bytes", "output_bytes",
           "input_bytes", "input_and_output_bytes", "dense_input_and_output_bytes")


def duration(r):
    return int(r["encode_us"]) + int(r["multiply_us"])


def validate(rows, sizes, methods, rounds):
    groups = defaultdict(list)
    checksums, counts = {}, {}
    identity = None
    previous = None
    for r in rows:
        n, j, name = int(r["n"]), int(r["round"]), r["method"]
        if (n not in sizes or name not in methods or j not in range(rounds)
                or (r["vocab"], r["span"], r["seed"]) != ("8", "64", "271")):
            raise ValueError("unexpected fixture, round or method")
        if previous and at(r) <= previous:
            raise ValueError("timestamps are not increasing")
        previous = at(r)
        cpu = r["version"], r["midr"], r["cache_type"]
        if (int(cpu[0]) < 24 or int(cpu[1], 16) & 0xff00fff0 != 0x4100b760
                or not int(cpu[2], 16) or identity is not None and cpu != identity):
            raise ValueError("mixed CPU or app versions")
        identity = cpu
        if checksums.setdefault(n, r["checksum"]) != r["checksum"]:
            raise ValueError("output checksum mismatch")
        if duration(r) <= 0 or int(r["multiply_us"]) <= 0 or int(r["encode_us"]) < 0:
            raise ValueError("invalid time")
        if name in DENSE and (int(r["left_bytes"]) != 4*n*n or int(r["encode_us"]) != 0):
            raise ValueError("invalid dense input size or time")
        div, parts, flags = (int(r[k]) for k in ("cycles_per_tick", "pmu_segments", "overflow"))
        if div != (64 if n >= 1024 else 1) or flags & ~0x700:
            raise ValueError("invalid divider or overflow mask")
        if parts != counts.setdefault((n, name), parts) or parts < 1:
            raise ValueError("inconsistent segment count")
        if n < 1024 and parts != 1 or n >= 1024 and parts <= 1:
            raise ValueError("wrong segmentation")
        if name in DENSE and n >= 1024 and parts != 1 + ((n+63)//64)*((n+255)//256):
            raise ValueError("wrong number of dense strips")
        if name not in DENSE and (int(r["left_bytes"]), parts) != layout(n, name):
            raise ValueError("wrong dictionary size or segment count")
        ticks, access, miss = (int(r[k]) for k in ("cycle_ticks", "l1d_access", "l1d_miss"))
        if (min(ticks, access, miss) < 0 or max(ticks, access, miss) >= parts << 32
                or not flags & 0x400 and not ticks or not flags & 0x100 and not access
                or not flags & 0x300 and miss > access):
            raise ValueError("impossible PMU values")
        series = groups[n, j]
        if int(r["order"]) != len(series):
            raise ValueError("invalid order index")
        series.append(r)
    for n in sizes:
        for j in range(rounds):
            names = [r["method"] for r in groups[n, j]]
            if set(names) != set(methods) or len(names) != len(methods):
                raise ValueError(f"incomplete n={n} round={j}")
            if j%2 and names[::-1] != [r["method"] for r in groups[n, j-1]]:
                raise ValueError("order not reversed")
    return groups


def cycle(r):
    if int(r["overflow"]) & 0x400:
        return None
    return int(r["cycle_ticks"]) * int(r["cycles_per_tick"])


def mhz(r):
    # Microsecond quantization and PMU entry/exit costs dominate short jobs.
    c = cycle(r)
    if c is not None and duration(r) >= 1000:
        return c / duration(r)
    return None


def stat(v, f=median, digits=4):
    return f"{f(v):.{digits}f}" if v else ""


def summary(rows, pilot=False, calibration=None):
    if not rows:
        raise ValueError("no large trials")
    if pilot:
        sizes, methods, rounds = (32, 256, 1024), PILOT, 2
    else:
        sizes, methods, rounds = SIZES, sweep_methods(int(rows[0]["version"]), calibration), 6
    groups = validate(rows, sizes, methods, rounds)
    for n in sizes:
        series = defaultdict(list)
        for j in range(rounds):
            for r in groups[n, j]:
                series[r["method"]].append(r)
        base = min((name for name in DENSE if name in series),
                   key=lambda name: median(map(duration, series[name])))
        for name in methods:
            sample = series[name]
            times = list(map(duration, sample))
            left, matrix = int(sample[0]["left_bytes"]), 4*n*n
            clocks = [mhz(r) for r in sample if mhz(r) is not None]
            cycles = [cycle(r) for r in sample if cycle(r) is not None]
            access = [int(r["l1d_access"]) for r in sample if not int(r["overflow"]) & 0x100]
            misses = [int(r["l1d_miss"]) for r in sample if not int(r["overflow"]) & 0x200]
            miss_pct = [100*int(r["l1d_miss"])/int(r["l1d_access"]) for r in sample
                        if not int(r["overflow"]) & 0x300]
            ratios, cr, matched = [], [], []
            for b, r in zip(series[base], sample):
                ratios.append(duration(b)/duration(r))
                if cycle(b) and cycle(r):
                    cr.append(cycle(b)/cycle(r))
                if mhz(b) and mhz(r) and max(mhz(b), mhz(r)) <= 1.01*min(mhz(b), mhz(r)):
                    matched.append(ratios[-1])
            yield [n, name, base, rounds, sample[0]["pmu_segments"],
                   stat(times, digits=1), min(times), max(times),
                   stat(ratios), stat(ratios, min), stat(ratios, max), len(cr), stat(cr),
                   len(matched), stat(matched), stat(cycles, digits=1),
                   stat(clocks), stat(clocks, min), stat(clocks, max),
                   len(access), stat(access, digits=1), len(misses), stat(misses, digits=1),
                   stat(miss_pct), stat([int(r["encode_us"]) for r in sample], digits=1),
                   stat([int(r["multiply_us"]) for r in sample], digits=1),
                   left, matrix, matrix, left+matrix, left+2*matrix, 3*matrix]


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--pilot", action="store_true")
    parser.add_argument("--calibration", type=Path)
    parser.add_argument("files", type=Path, nargs="+")
    args = parser.parse_args()
    data = [r for path in args.files for r in records(path)]
    w = csv.writer(sys.stdout, lineterminator="\n")
    w.writerow(COLUMNS)
    w.writerows(summary(data, args.pilot, args.calibration))
