#!/usr/bin/env python3
"""Recompute the independent preflight gate from benchcheck's raw rows."""

import csv
from pathlib import Path


def check(path):
    with path.open(newline="") as f:
        rows = list(csv.DictReader(f))
    if len(rows) != 192:
        raise ValueError(f"{path}: expected six batches of 32")
    all_ns = []
    passed = 0
    for batch in range(6):
        values = []
        reps = int(rows[batch * 32]["reps"])
        for i, row in enumerate(rows[batch * 32: batch * 32 + 32]):
            if (int(row["batch"]), int(row["index"]), int(row["reps"])) != (batch, i, reps):
                raise ValueError(f"{path}: unexpected order or repetition count")
            duration = int(row["wall_ns"])
            if duration <= 0 or reps <= 0:
                raise ValueError(f"{path}: invalid time or repetition count")
            values.append(duration / reps)
        values.sort()
        passed += values[28] <= 1.10 * values[3]
        all_ns.extend(values)
    all_ns.sort()
    lo, hi = all_ns[19], all_ns[-20]
    start = passed >= 5 and hi <= 1.10 * lo and round(lo, 2) <= 18700
    print(f"{path.parent.parent.name} {path.stem} passed={passed}/6 "
          f"lower_ns={lo:.2f} upper_ns={hi:.2f} dispersion={hi/lo:.5f} start={start}")
    return start


def replay(folder):
    attempts = sorted(folder.glob("before-*.csv"), key=lambda p: int(p.stem.split("-")[1]))
    if not attempts:
        raise ValueError(f"{folder}: no raw windows")
    for i, path in enumerate(attempts, start=1):
        if path.name != f"before-{i}.csv" or check(path) != (i == len(attempts)):
            raise ValueError(f"{folder}: expected the first passing screen to start the trial")


if __name__ == "__main__":
    base = Path(__file__).resolve().parents[2] / "results" / "simulcheck"
    for folder in sorted(base.glob("*/preflight")):
        replay(folder)
