"""Recompute the three design studies without using their stored conclusions."""
import csv
from pathlib import Path
import subprocess
import sys

from armprobe.report import require


ROOT = Path(__file__).resolve().parents[1]
DEST = ROOT/"results"/"chain-bag"


def lines(program, *args):
    return subprocess.check_output([sys.executable, "-B", "tools/"+program+".py", *args],
                                   text=True, cwd=ROOT).splitlines()


def table(name, actual, count):
    with (DEST/name).open() as f:
        recorded = list(csv.reader(f))
    require(len(recorded) == count+1 and actual == recorded, "changed "+name)
    print("checked", name, count)


def main():
    print(*lines("bag_padding"))
    padding = lines("bag_padding", "--all", "--verify-controls")
    table("padding.csv", list(csv.reader(padding)), 60)
    rows = lines("bag_rows", "--all")
    print(rows[0])
    start = next(i for i, line in enumerate(rows) if line.startswith("case,"))
    end = next(i for i, line in enumerate(rows) if line.startswith("all cases "))
    table("rows.csv", list(csv.reader(rows[start:end])), 50)
    partial = lines("bag_partial", "--corpus")
    print(partial[0], partial[-1])
    table("partial.csv", [line.split() for line in partial[1:-1]], 17)


if __name__ == "__main__":
    main()
