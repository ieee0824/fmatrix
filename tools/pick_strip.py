"""Select one additional dense control before evaluating the structured sweep.

Only independent, uniform, uncompressed 512 and 768 squares determine the
choice. Compare within each round against packed, with equal log weight
for both shapes. Do not silently drop trials or substitute the large data.
"""
import argparse
from collections import defaultdict
import csv
import math
from pathlib import Path
from statistics import median
import sys

SIZES = (512, 768)
CANDIDATES = ("vector4", "vector4-w16", "vector4-w32", "vector4-w64",
              "vector4-w32h16", "vector4-w32h128", "scalar4-w32")
NAMES = ("packed", *CANDIDATES)


def select(rows):
    by = defaultdict(dict)
    crcs = {}
    identity = set()
    for r in rows:
        n = int(r["n"])
        if int(r["round"]) == -1 or n not in SIZES:
            continue
        i, name = int(r["round"]), r["method"]
        if (i not in range(6) or r["kind"] != "random" or int(r["version"]) != 25
                or int(r["m"]) != n or int(r["k"]) != n or name not in NAMES
                or int(r["request_bytes"]) != 24+8*n*n or int(r["left_bytes"]) != 4*n*n
                or int(r["reps"]) != 1 or not 0 <= float(r["max_error"]) <= 2e-5
                or r["crc"] != crcs.setdefault(n, r["crc"])):
            raise ValueError("unexpected input, version or output")
        identity.add((r["midr"], r["cache_type"]))
        group = by[n, i]
        if name in group or len(group) != int(r["order"]):
            raise ValueError("bad run order")
        us, cycles = int(r["device_us"]), int(r["cycles"])
        if (int(r["overflow"]) or min(us, cycles) <= 0 or not 690 <= cycles/us <= 710):
            raise ValueError("invalid measurement or clock")
        group[name] = (us, cycles)
    if identity != {("410fb767", "1d152152")}:
        raise ValueError("unexpected board")
    for n in SIZES:
        for i in range(6):
            group = by[n, i]
            if set(group) != set(NAMES) or (i%2 and list(group) != list(reversed(by[n, i-1]))):
                raise ValueError("missing trial or order not reversed")
    def score(name, metric):
        return [median(by[n, i]["packed"][metric] / by[n, i][name][metric]
                       for i in range(6)) for n in SIZES]
    data = []
    for name in CANDIDATES:
        times, cycles = score(name, 0), score(name, 1)
        data.append((name, *times, math.sqrt(math.prod(times)), math.sqrt(math.prod(cycles))))
    return sorted(data, key=lambda r: (-r[3], r[0]))


def calibrate(path):
    if path is None:
        raise ValueError("supply the independent random trials with --calibration FILE")
    with Path(path).open() as f:
        return select(csv.DictReader(f))


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--first", action="store_true", help="print just the selected name")
    parser.add_argument("calibration", type=Path)
    args = parser.parse_args()
    ranking = calibrate(args.calibration)
    if args.first:
        print(ranking[0][0])
        sys.exit(0)
    output = csv.writer(sys.stdout, lineterminator="\n")
    output.writerow(("method", "ratio_512", "ratio_768", "time_score", "cycle_score"))
    for name, *values in ranking:
        output.writerow((name, *(f"{v:.7f}" for v in values)))
