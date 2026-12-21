"""Check that the independent trials use identical bytes within each family."""
import argparse
from collections import defaultdict
import csv
from pathlib import Path
from statistics import median
import sys

from controls import records

RAW = ("packed", "vector4-w16", "vector4-w32", "vector4-w32h128")
CODED = ("adaptive24", "vector4-w16-24", "vector4-w32-24")
SHAPES = {"random": ((64, 64, 64), (127, 127, 127), (255, 257, 259), (2048, 128, 512),
                     (512, 512, 512), (768, 768, 768)), "spread": ((512, 512, 512),)}
COMPARISONS = (("packed", "vector4-w32h128"), ("packed", "vector4-w32-24"),
               ("vector4-w32h128", "vector4-w32-24"),
               ("adaptive24", "vector4-w32-24"), ("vector4-w16", "vector4-w16-24"),
               ("vector4-w32", "vector4-w32-24"))


def check(kind, data):
    trials = defaultdict(dict)
    headers = {}
    for r in data:
        dims = tuple(int(r[k]) for k in ("m", "k", "n"))
        m, k, n = dims
        name, j = r["method"], int(r["round"])
        if (r["kind"] != kind or dims not in SHAPES[kind] or name not in RAW+CODED
                or j not in range(-1, 6) or int(r["version"]) != 25
                or not 0 <= float(r["max_error"]) <= 2e-5 or int(r["device_us"]) <= 0):
            raise ValueError("invalid test or inaccurate output")
        header = int(r["request_bytes"])-24, int(r["left_bytes"]), r["crc"], r["reps"]
        if headers.setdefault((dims, name in RAW), header) != header:
            raise ValueError("mismatched request within family")
        if name in RAW and header[:2] != (4*(m+n)*k, 4*m*k):
            raise ValueError("invalid dense sizes")
        group = trials[dims, j]
        if len(group) != int(r["order"]) or name in group:
            raise ValueError("unexpected trial order")
        if j >= 0 and (int(r["overflow"]) or int(r["cycles"]) <= 0 or r["midr"] != "410fb767"
                       or r["cache_type"] != "1d152152" or
                       not 0 <= int(r["l1d_miss"]) <= int(r["l1d_access"])):
            raise ValueError("invalid counters")
        group[name] = r
    for dims in SHAPES[kind]:
        for j in range(-1, 6):
            group = trials[dims, j]
            if set(group) != set(RAW + CODED):
                raise ValueError("incomplete trial")
            if j > 0 and j%2 and list(group) != list(reversed(trials[dims, j-1])):
                raise ValueError("order not reversed")
        for before, after in COMPARISONS:
            pairs = [(trials[dims, j][before], trials[dims, j][after]) for j in range(6)]
            if any(b["reps"] != a["reps"] for b, a in pairs):
                raise ValueError("different repetition counts")
            def ratios(k):
                return [int(b[k])/int(a[k]) for b, a in pairs]
            times, cycles = ratios("device_us"), ratios("cycles")
            if any(abs(t/c-1) > .02 for t,c in zip(times, cycles)):
                raise ValueError("check clock drift")
            raw, compact = (headers[dims, f][0] for f in (True, False))
            yield (kind, *dims, before, after, raw, compact,
                   *(f"{v:.6f}" for v in (median(times), min(times), max(times),
                                            median(cycles), median(ratios("l1d_miss")))))


if __name__ == "__main__":
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("prefix")
    args = p.parse_args()
    w = csv.writer(sys.stdout, lineterminator="\n")
    w.writerow(("kind", "m", "k", "n", "base", "candidate", "raw_bytes", "compressed_bytes",
                "paired_ratio", "min_ratio", "max_ratio", "cycle_ratio", "miss_ratio"))
    for kind in SHAPES:
        w.writerows(check(kind, records(Path(f"{args.prefix}-confirm-{kind}.csv"))))
