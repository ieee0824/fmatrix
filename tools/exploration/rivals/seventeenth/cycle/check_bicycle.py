"""Rerun two-cycle feasibility; decode and independently check the positive witnesses."""
import argparse
import csv
from io import StringIO
from math import comb
from pathlib import Path
import subprocess
import sys

ROOT = Path(__file__).resolve().parent
sys.path.insert(0, str(ROOT.parents[3]))
from row_token_bounds import adjacency, depth_counts
from row_token_dual import assignment, farthest


def decode(record):
    edges, colours = set(), []

    def connect(i, j):
        edge = min(i, j), max(i, j)
        assert i != j and edge not in edges
        edges.add(edge)

    def roots(seq):
        chain, stack = [], []
        for token in seq:
            if token == ".":
                stack.pop()
                continue
            assert token in "RB"
            v = len(colours)
            colours.append(token)
            if stack:
                connect(stack[-1], v)
            else:
                if chain:
                    connect(chain[-1], v)
                chain.append(v)
            stack.append(v)
        assert not stack
        return chain

    def between(a, b, seq):
        inner = roots(seq)
        if not inner:
            connect(a, b)
        else:
            connect(a, inner[0])
            connect(inner[-1], b)

    fields = record["witness"].split("|")
    if record["kind"] == "theta":
        assert len(fields) == 5
        a, = roots(fields[0])
        b, = roots(fields[4])
        for field in fields[1:4]:
            between(a, b, field)
    else:
        assert len(fields) == 3
        path = roots(fields[1])
        for a, field in zip((path[0], path[-1]), (fields[0], fields[-1])):
            between(a, a, field)
    n, r = int(record["n"]), int(record["r"])
    assert n == len(colours) and len(edges) == n+1 and colours.count("R") == r
    perm = sorted(range(n), key=lambda x: colours[x] != "R")
    return adjacency(n, {(perm.index(u), perm.index(v)) for u, v in edges})


def verify(rows):
    reached = 0
    want = [(n, r, k) for lo, hi, extra in ((3, 8, 1), (4, 6, 2), (5, 6, 3))
            for r in range(lo, hi+1) for n in [3*r+extra] for k in ("theta", "bar")]
    assert [(int(item["n"]), int(item["r"]), item["kind"]) for item in rows] == want
    for rec, (n, r, k) in zip(rows, want, strict=True):
        good = rec["feasible"] == "true"
        assert int(rec["threshold"]) == 2*r-2
        assert good == (k == "theta" and r <= 6 and n <= 3*r+2)
        if good:
            graph = decode(rec)
            hist = depth_counts(graph, r)
            d, _, target = farthest(graph, r)
            assert len(hist)-1 == int(rec["steps"]) == d == assignment(graph, r, target) <= 2*r-2
            assert sum(hist) == comb(n, r)
            reached += sum(hist)
        else:
            assert rec["feasible"] == "false" and rec["witness"] == "-" and rec["steps"] == "-1"
    return reached


def run():
    rows = []
    for lo, hi, extra in ((3, 8, 1), (4, 6, 2), (5, 6, 3)):
        cmd = ["go", "run", ".", "-two", "-lo", str(lo), "-hi", str(hi), "-extra", str(extra)]
        for line in subprocess.check_output(cmd, cwd=ROOT, text=True).splitlines():
            *fields, how = line.split()
            rows.append(dict([s.split("=", 1) for s in fields], witness=how))
    return rows


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true")
    parser.add_argument("--offline", action="store_true", help="retest only saved positive constructions and roster")
    args = parser.parse_args()
    path = ROOT/"bicycles.csv"
    rows = list(csv.DictReader(path.read_text().splitlines())) if args.offline else run()
    reached = verify(rows)
    buf = StringIO()
    writer = csv.DictWriter(buf, fieldnames=rows[0].keys(), lineterminator="\n")
    writer.writeheader()
    writer.writerows(rows)
    if args.check or args.offline:
        assert path.read_bytes() == buf.getvalue().encode()
    else:
        path.write_text(buf.getvalue())
    print(len(rows), "two-cycle searches,", reached, "targets in independent BFS checks")
