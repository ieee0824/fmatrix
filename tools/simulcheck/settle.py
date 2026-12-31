"""Replay every optional warmup before the predeclared scatter comparison."""
import csv
import gzip
from itertools import groupby
from pathlib import Path


def require(test, message):
    if not test:
        raise ValueError(message)


def audit(base, seed):
    with gzip.open(base / f"product-{seed}.csv.gz", "rt") as f:
        order = list(dict.fromkeys(r["case"] for r in csv.DictReader(f)))
    seen = []
    attempts = 0
    capped = 0
    with gzip.open(base / f"settle-{seed}.csv.gz", "rt") as f:
        for case, rows in groupby(csv.DictReader(f), key=lambda r: r["case"]):
            seen.append(case)
            passed = steps = 0
            for step, items in groupby(rows, key=lambda r: r["step"]):
                chunk = list(items)
                require(steps == int(step) < 16 and passed < 2, (case, step))
                require([int(r["index"]) for r in chunk] == list(range(32)), (case, step))
                require(all(int(r["series"]) == seed and int(r["reps"]) == int(chunk[0]["reps"]) > 0
                            for r in chunk), (case, step))
                v = sorted(int(r["wall_ns"]) for r in chunk)
                require(v[0] > 0, (case, step))
                passed = passed + 1 if 10*v[28] <= 11*v[3] else 0
                steps += 1
            require(passed == 2 or steps == 16, (case, steps))
            capped += passed != 2
            attempts += steps
    require(seen == order and len(seen) == 18, seed)
    print(seed, len(seen), "jobs", attempts, "warmup windows", capped, "unsettled at cap")


if __name__ == "__main__":
    for s in (57401, 57402):
        audit(Path(__file__).resolve().parents[2] / "results/simulcheck/scatter/raw", s)
