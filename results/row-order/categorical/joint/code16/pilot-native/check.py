"""Verify the exclusion without relaxing the timing validators."""
import csv
import gzip
from pathlib import Path

ROOT = Path(__file__).resolve().parent
DIGEST = "6a4295463d2f74012ce36324a653191dadfdf7a27477f3c3dbd3417438c5c0ec"


def check():
    for test in ("full", "pack"):
        for run, expected in zip(("", "repeat"), (0, 0) if test == "full" else (66, 50)):
            d = ROOT / test / run
            if (d / "program.sha256").read_text().split()[0] != DIGEST:
                raise ValueError("changed executable")
            n = bad = 0
            with gzip.open(d / "raw.csv.gz", "rt") as f:
                for row in csv.DictReader(f):
                    n += 1
                    if min(int(row[k]) for k in ("reps", "wall_ns", "thread_ns", "pre_ns", "post_ns")) <= 0:
                        raise ValueError("invalid auxiliary field")
                    if int(row["cpu_ns"]) <= 0:
                        if row["method"] != "setup-dense" or row["cpu_ns"] != "0":
                            raise ValueError("unexpected zero or negative sample")
                        bad += 1
            if (n, bad) != (32256, expected):
                raise ValueError((d, n, bad))
            print(test, run or "first", n, bad)


if __name__ == "__main__":
    check()
