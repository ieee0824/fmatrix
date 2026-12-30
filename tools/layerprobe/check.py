#!/usr/bin/env python3
"""Check the sizes and operation counts against independent closed forms."""
import csv
from math import comb
from pathlib import Path
import sys

SHAPES = [(8, 4), (12, 6), (16, 8), (18, 9), (20, 2), (20, 4),
          (20, 8), (20, 10), (22, 11), (24, 12)]
HERE = Path(__file__).resolve().parents[2]


def main(path):
    with path.open(newline="") as source:
        data = list(csv.DictReader(source))
    if len(data) != len(SHAPES):
        raise ValueError("wrong number of shapes")
    total = 0
    for row, (k, r) in zip(data, SHAPES):
        n = comb(k, r)
        low = sum(comb(k, j) for j in range(r))
        scratch = 2 * (r + 1) + comb(r + 2, 2)
        expected = {
            "points": k, "weight": r, "order": n, "dense_B": 8*n*n,
            "work_B": 8*(low+n+scratch), "cube_B": 8 << k,
            "multiplies": low + n*(r % 2), "adds": (2*(k-r)+1)*low,
            "cube_adds": k << k, "checked": n,
        }
        for key, value in expected.items():
            if int(row[key]) != value:
                raise ValueError((k, r, key, value, row[key]))
        if not 16*(r+1) <= int(row["plan_B"]) <= 128+24*(r+1):
            raise ValueError("unexpected descriptor size")
        if not 0 <= int(row["weighted_sum"], 16) < 1 << 64:
            raise ValueError("invalid checksum")
        total += n
    print(len(data), "shapes", total, "checked outputs")


if __name__ == "__main__":
    main(Path(sys.argv[1]) if len(sys.argv) > 1 else
         HERE / "results" / "factorgrid" / "implicit.csv")
