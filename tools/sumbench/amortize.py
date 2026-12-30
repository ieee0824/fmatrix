#!/usr/bin/env python3
"""Estimate reuse thresholds for fixed, declared comparison sets.

Timing inputs are separately measured medians. A reuse estimate is
supported only when the existing paired rule passes every comparison.
The fixed-repeat cost model is descriptive, not a new timing decision.
"""
import argparse
import csv
from decimal import Decimal
import io
from pathlib import Path

from merge_report import PRIOR, pairs

PANEL = (1, 10, 100, 1000, 10000, 100000)
ROOT = Path(__file__).resolve().parents[2] / "results"


def number(x):
    return format(x, ".8f")


def estimate(directory, tape):
    check = pairs.require
    core = PRIOR | ({"tree", "stream", "stream-price"} if tape else set())
    study = ("binary", "grown", "grown-runs", "runs") if tape else ("tree", "half", "guard")
    rows = lambda name: pairs.table(directory / (name+".csv"))
    product = {(x["case"], x["n"], x["method"]): x for x in rows("product_times")}
    setup = {(x["case"], x["method"]): x for x in rows("setup_times")}
    recover = {(x["case"], x["n"], x["method"], x["reference"]): x for x in rows("recovery")}
    check(len(core) == (17 if tape else 14), "comparison set")
    names = sorted({k[0] for k in setup})
    check(len(names) == 28, "public roster")
    checks = (("integer", sorted(core)), ("dense", ["dense"]), ("csr", ["csr"]),
              ("tree" if tape else "half", ["tree" if tape else "half"]))
    for c in names:
        for width in ("1", "4"):
            for a in study:
                for title, group in checks:
                    if a in group:
                        continue
                    evidence = [recover[c, width, a, b] for b in group]
                    approved = all(x["supported"] == "1" for x in evidence)
                    row = {"case": c, "n": width, "method": a, "baseline": title,
                           "controls": len(group), "supported": int(approved)}
                    threshold = []
                    for series in ("1", "2"):
                        wall = "wall"+series
                        costs = {}
                        for b in group + [a]:
                            preparation = Decimal(0) if b == "dense" else Decimal(setup[c, b][wall])
                            product_ns = Decimal(product[c, width, b][wall])
                            costs[b] = preparation, product_ns
                        hits = ""
                        if approved:
                            hits = max(int(x["repeat"+series]) for x in evidence)
                            check(hits > 0, "nonpositive reuse count")
                            # Recheck the first *strict* win independently
                            # with decimal data as emitted by the clock study.
                            sa, pa = costs[a]
                            for b in group:
                                sb, pb = costs[b]
                                check(pb > pa and sa + hits*pa < sb + hits*pb, (c, width, a, b))
                            prev = hits - 1
                            check(not prev or any(sa + prev*pa >= costs[b][0] + prev*costs[b][1]
                                                  for b in group), (c, width, a, hits))
                            threshold.append(hits)
                        row["repeat"+series] = hits
                        for r in PANEL:
                            def total(b):
                                s, p = costs[b]
                                return s + r*p
                            choice = min(group, key=lambda b: (total(b), b))
                            row[f"best_{r}_{series}"] = choice
                            row[f"ratio_{r}_{series}"] = number(total(choice) / total(a))
                    row["repeat_both"] = max(threshold) if approved else ""
                    yield row


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--check", action="store_true")
    ap.add_argument("--tape", action="store_true")
    args = ap.parse_args()
    dest = ROOT / ("tapebench" if args.tape else "mergebench")
    data = list(estimate(dest, args.tape))
    pairs.require(len(data) == 56 * (16 if args.tape else 11), "reuse model count")
    buf = io.StringIO(newline="")
    w = csv.DictWriter(buf, fieldnames=list(data[0]), lineterminator="\n")
    w.writeheader()
    w.writerows(data)
    path = dest / "amortized.csv"
    if args.check:
        pairs.require(path.read_bytes() == buf.getvalue().encode(), path)
    else:
        path.write_bytes(buf.getvalue().encode())
    print("checked", len(data), "reuse models")


if __name__ == "__main__":
    main()
