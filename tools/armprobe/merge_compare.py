"""Audit historical and current ARMv6 runs without rewriting the original files.

Each input file from a current probe has already passed the full dense-product
oracle. Require two shifts to agree exactly. Across compiler revisions, report
event changes separately while requiring all structural fields to agree.
"""
import argparse
from collections import Counter
import csv
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
REFERENCE = ROOT / "results" / "mergebench"
COUNTERS = {"insns", "loads", "stores", "read_B", "write_B", "stack_read_B",
            "stack_write_B", "l1_rmiss", "l1_wmiss", "l1_dirty_evictions", "l1_dirty_end"}


def read(path):
    with path.open(newline="") as stream:
        return list(csv.DictReader(stream))


def compare(name, low, high):
    reference = read(REFERENCE / (name + "_arm.csv"))
    data = read(low)
    if not data or data != read(high) or len(data) != len(reference):
        raise ValueError(f"{name}: missing records or two virtual clock settings disagree")
    changes = Counter()
    for i, (before, after) in enumerate(zip(reference, data, strict=True)):
        if before.keys() != after.keys() or after["phase"] != ("prepare", "mul", "transpose")[i % 3]:
            raise ValueError(f"{name}: unexpected row {i}")
        diff = {k for k in before if before[k] != after[k]}
        if diff - COUNTERS:
            raise ValueError(f"{name}: result or structure changed at {i}: {sorted(diff)}")
        if diff:
            changes[after["phase"], "events"] += 1
            if "insns" in diff:
                changes[after["phase"], "instructions"] += 1
    print(name, len(data)//3, "programs,", sum(int(x["checked"]) for x in data),
          "elements, differing records vs historical executable", dict(sorted(changes.items())))


if __name__ == "__main__":
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("suite", choices=("tapes", "search", "budget"))
    ap.add_argument("shift3", type=Path)
    ap.add_argument("shift7", type=Path)
    args = ap.parse_args()
    compare(args.suite, args.shift3, args.shift7)
