#!/usr/bin/env python3
"""Require the 28 original matrices and every matched control."""
from pathlib import Path
import sys

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
from starbench.study_report import Study, pairs

BASE = pairs.ROOT / "results" / "mergebench"
TREES = {"tree", "sparse-tree", "cores", "waves", "guard", "greedy", "half", "chain", "byrow", "guard-rows"}
PRIOR = pairs.CONTROL | {"prefix", "trie", "priced", "nosplit", "rowsum"}
COMPARE = {"tree", "cores", "waves", "guard", "greedy", "half", "byrow", "guard-rows"}
GROUPS = {
    "primary": ({"tree"}, PRIOR),
    "reference": ({"tree"}, PRIOR | {"blas"}),
    "prefix": ({"tree"}, {"trie"}),
    "balance": ({"tree"}, {"half"}),
    "direct": ({"tree"}, {"dense", "blas"}),
    "alternatives": (COMPARE - {"tree"}, PRIOR),
    "all": ({"tree", "half", "guard", "byrow"}, TREES | PRIOR | {"blas"}),
}


class MergeStudy(Study):
    def roster(self, cases, phase):
        widths = (0,) if phase == "setup" else (1, 4)
        return {(c, n): (set(plans) - (self.free if n == 0 else set())) | {"duplicate", "blas"}
                for c, plans in cases.items() for n in widths}


STUDY = MergeStudy(BASE, "merge", (35001, 35002), "tree", COMPARE, GROUPS, {"dense"})


def cases_by_name():
    meta = pairs.table(pairs.ROOT / "results" / "row-order" / "varied" / "cases.csv")
    fixtures = {x["case"]: x for x in meta}
    pairs.require(len(fixtures) == len(meta) == 28 and len(PRIOR) == 14, "matrix roster")
    old = {(x["case"], x["method"]): x for x in pairs.table(pairs.DEST / "counts.csv")}
    cases = {name: {} for name in fixtures}
    for row in pairs.table(BASE / "counts.csv"):
        name, m = row["case"], row["method"]
        if name not in fixtures:
            continue
        f = fixtures[name]
        pairs.require(all(f[k] == row[k] for k in ("m", "k", "nnz")) and row["group"] == f["band"], row)
        plans = cases[name]
        pairs.require(m not in plans, row)
        plans[m] = row
        pairs.require(0 <= int(row["payload_B"]) <= int(row["retained_B"]), row)
        pairs.require(min(int(row[k]) for k in ("work1_B", "adds", "muls")) >= 0, row)
        if m in PRIOR:
            prev = old[name, m]
            pairs.require(all(row[k] == prev[k] for k in ("adds", "muls", "payload_B")), row)
            pairs.require(row["work1_B"] == prev["work_B_per_rhs"], row)
    for name, v in cases.items():
        pairs.require(set(v) == TREES | PRIOR, name)
        d = v["dense"]
        pairs.require(int(d["k"]) == 128 and int(d["muls"]) == int(d["m"])*128, name)
        best = int(v["tree"]["adds"])
        for m in TREES | {"prefix", "trie"}:
            pairs.require(int(v[m]["muls"]) == 0, v[m])
            if m not in {"byrow", "guard-rows"}:
                pairs.require(int(v[m]["adds"]) >= best, v[m])
        for m in ("cores", "waves", "sparse-tree"):
            pairs.require(int(v[m]["adds"]) == best, v[m])
        pairs.require(v["chain"]["adds"] == v["prefix"]["adds"], name)
        for f in ("active", "cores", "widest", "split_checks"):
            pairs.require(v["cores"][f] == v["waves"][f], name)
        g = v["guard"]
        r, lo = int(g["mandatory"]), int(g["lower"])
        pairs.require(0 <= r <= lo <= best and (r == lo) == (best == r), name)
    return cases


if __name__ == "__main__":
    STUDY.run(cases_by_name())
