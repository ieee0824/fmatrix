"""Offline size study on the 8192-square fixture. Never opens a USB port.

Generate real compressed requests for each budget. Enumerate all useful
regular grid sizes independently of the Go planner for the raw comparison.
"""
import argparse
import csv
import json
from pathlib import Path
import subprocess
import sys

from products import inputs
from tiled_trial import CASE, N, PLAN, plan

LIMITS = (8, 12, 16, 24, 32, 39, 40, 48, 64, 145)


def dense(n, budget):
    # One smallest possible width per distinct number of intervals.
    bands = {}
    for w in range(1, n+1):
        bands.setdefault((n+w-1)//w, w)
    best = None
    for p, h in bands.items():
        for q, w in bands.items():
            req, out = 24+4*n*(h+w), 4*h*w
            if (req > 129 << 20 or out > 64 << 20 or n*h*w > 1 << 36
                    or req+out > budget):
                continue
            item = (4*n*n*(p+q)+24*p*q, req+out, h, w, p*q)
            if best is None or item < best:
                best = item
    if best is None:
        raise ValueError("budget cannot fit a dot product")
    total, peak, h, w, count = best
    return dict(raw_rows=h, raw_cols=w, raw_requests=count, raw_peak=peak,
                raw_payload=total-24*count)


def measure(r, limit):
    parts = r["tiles"]
    first, size, peak = 0, 0, 0
    for t in parts:
        w = t["n"]
        req = t["encoded_bytes"]+24
        if (t.get("first_row", 0) or t["first_column"] != first or not 0 < w <= 1024
                or w % 8 or t["m"] != N or t["k"] != N or t["mode"] != 54
                or not t["fits"] or not t["stream"] or not 24 < req <= 129 << 20
                or t["format"] != "patch16-combined"
                or t["input_bytes"] != 4*N*(N+w) or t["output_bytes"] != 4*N*w):
            raise ValueError("wrong encoded partition")
        first += w
        size += t["encoded_bytes"]
        peak = max(peak, req+t["output_bytes"])
    if (first != N or peak > limit << 20 or r["budget_bytes"] != limit << 20
            or r["max_request_plus_product_bytes"] != peak or r["encoded_bytes"] != size
            or (r["m"],r["k"],r["n"]) != (N,)*3
            or r["input_bytes"] != 8*N*N or r["output_bytes"] != 4*N*N):
        raise ValueError("wrong encoded totals")
    return dict(budget_mib=limit, **dense(N, limit << 20), encoded_rows=N,
                encoded_max_cols=max(t["n"] for t in parts), encoded_requests=len(parts),
                encoded_peak=peak, encoded_payload=size)


def split_cost(rows):
    # The right panels are disjoint. The only payload repeated on each
    # extra request is the dictionary, its corrections, and two lengths.
    a, b = rows[0], rows[-1]
    left, remainder = divmod(a["encoded_payload"]-b["encoded_payload"],
                             a["encoded_requests"]-b["encoded_requests"])
    right = b["encoded_payload"]-b["encoded_requests"]*left
    if (remainder or min(left, right) < 1 or any(
            r["encoded_requests"]*left+right != r["encoded_payload"] for r in rows)):
        raise ValueError("inconsistent repeated left operand")
    return left, right


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--client", default="build/fmctl")
    p.add_argument("--generator", default="build/fmfiles")
    args = p.parse_args()
    cmd = [args.client, *inputs(CASE, args.generator), "-pack-output", "-plan-version", "27"]
    rows = []
    for limit in LIMITS:
        opts = [*cmd, "-tile-mib", str(limit)]
        raw = json.loads(subprocess.check_output(
            [*opts, "-format", "patch16-combined", "-tile-packed", "plan"]))
        row = measure(raw, limit)
        if limit == 40 and plan(raw) != json.loads(PLAN.read_text()):
            raise ValueError("different input sizes from the real run plan")
        if limit in (40, 145):
            check = json.loads(subprocess.check_output([*opts, "-format", "vector4-w32h128", "plan"]))
            if (check["encoded_bytes"] != row["raw_payload"] or
                    check["max_request_plus_product_bytes"] != row["raw_peak"] or
                    len(check["tiles"]) != row["raw_requests"]):
                raise ValueError("Go and enumerated FP32 grids disagree")
        rows.append(row)
    left, right = split_cost(rows)
    for row in rows:
        row.update(repeated_left_bytes=left, distinct_right_bytes=right)
    w = csv.DictWriter(sys.stdout, fieldnames=list(rows[0]), lineterminator="\n")
    w.writeheader()
    w.writerows(rows)


if __name__ == "__main__":
    main()
