#!/usr/bin/env python3
"""Check all compact interpreters against the same public controls."""
from pathlib import Path
import sys

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
from sumbench import merge_report as previous

pairs = previous.pairs
BASE = pairs.ROOT / "results" / "tapebench"
CONTROLS = previous.PRIOR | {"tree", "stream", "stream-price"}
NEW = {"binary", "binary-scalar", "fold", "trim", "runs", "stages", "rings", "carry", "first", "grown", "grown-runs"}
GROUPS = {
    "primary": ({"binary"}, CONTROLS),
    "reference": ({"binary"}, CONTROLS | {"blas"}),
    "tree": (NEW, {"tree"}),
    "compact": (NEW - {"binary"}, {"binary"}),
    "alternatives": (NEW - {"binary"}, CONTROLS),
    "direct": (NEW, {"dense", "blas"}),
    "all": ({"binary", "runs", "grown", "grown-runs"}, NEW | CONTROLS | {"blas"}),
}
STUDY = previous.MergeStudy(BASE, "tape", (43201, 43202), "binary", NEW, GROUPS, {"dense"})


def cases_by_name():
    old = previous.cases_by_name()
    cases = {c: {} for c in old}
    metrics = ("adds", "muls", "payload_B", "retained_B", "work1_B")
    for row in pairs.table(BASE / "counts.csv"):
        c, name = row["case"], row["method"]
        pairs.require(c in cases and name not in cases[c], row)
        pairs.require(all(row[k] == old[c]["dense"][k] for k in ("group", "m", "k", "nnz")), row)
        pairs.require(all(int(row[k]) >= 0 for k in metrics), row)
        pairs.require(int(row["retained_B"]) >= int(row["payload_B"]), row)
        pairs.require(int(row["work4_B"]) >= int(row["work1_B"]), row)
        if name in old[c]:
            pairs.require(all(row[k] == old[c][name][k] for k in metrics), row)
        cases[c][name] = row

    def indexed(path, field, choose):
        out = {}
        for row in pairs.table(previous.BASE / path):
            c = row["case"]
            if c not in cases or not choose(row):
                continue
            key = (c, row[field]) if field else c
            pairs.require(key not in out, key)
            out[key] = row
        return out

    encoded = indexed("encoding.csv", "method", lambda r: True)
    tapes = indexed("tapes.csv", "method", lambda r: True)
    runs = indexed("runs.csv", None, lambda r: r["limit"] == "0" and r["price"] == "4")
    stages = indexed("stages.csv", None, lambda r: r["limit"] == "0" and r["shared_price"] == "6")
    schedules = indexed("schedules.csv", None, lambda r: r["method"] == "growth" and r["base"] == "4")
    for c, x in cases.items():
        pairs.require(set(x) == NEW | CONTROLS, c)
        for method in ("binary", "fold", "trim", "first", "tree"):
            pairs.require(all(x[method][k] == tapes[c, method][k] for k in (*metrics, "work4_B")), x[method])
        for method in ("binary", "fold", "runs", "rings", "carry"):
            pairs.require(all(x[method][k] == encoded[c, method][k] for k in (*metrics, "work4_B")), x[method])
        pairs.require(all(x["runs"][k] == runs[c][k] for k in ("payload_B", "retained_B", "work1_B", "work4_B")), c)
        pairs.require(all(x["stages"][k] == stages[c][k] for k in ("payload_B", "retained_B", "work1_B", "work4_B")), c)
        pairs.require(all(x["binary-scalar"][k] == x["binary"][k] for k in metrics), c)
        for name in NEW:
            r = x[name]
            factor = 1 if name in ("binary-scalar", "first") else 4
            pairs.require(int(r["work4_B"]) == factor * int(r["work1_B"]) and int(r["muls"]) == 0, r)
            if name in ("grown", "grown-runs"):
                pairs.require(r["adds"] == schedules[c]["initial"], r)
            elif name != "trim":
                pairs.require(r["adds"] == x["tree"]["adds"], r)
        pairs.require(int(x["rings"]["work1_B"]) <= int(x["binary"]["work1_B"]), c)
        pairs.require(int(x["carry"]["payload_B"]) <= min(int(x[k]["payload_B"]) for k in ("runs", "fold")), c)
        pairs.require(x["stream"]["adds"] == x["rowsum"]["adds"], c)
    return cases


if __name__ == "__main__":
    STUDY.run(cases_by_name())
