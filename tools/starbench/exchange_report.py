#!/usr/bin/env python3
"""Validate the original roster and the paired, product-only follow-up."""
import sys

from parity_report import expected, fixtures
from study_report import Study, pairs

BASE = pairs.ROOT / "results" / "exchangebench"
NEW = {"axis", "pair", "overlap", "ends", "fused"}
GROUPS = {
    "primary": ({"fused"}, {"pair"}),
    "reuse": ({"fused"}, {"overlap"}),
    "boundary": ({"ends"}, {"overlap"}),
    "combine": ({"fused"}, {"ends"}),
    "original": ({"pair"}, {"axis", "overlap"}),
    "all": ({"pair", "fused", "ends"}, NEW | {"dense", "blas"}),
}
STUDY = Study(BASE, "exchange", (27301, 27302), "pair", NEW, GROUPS, {"dense"})


def cases_by_name():
    cases = {}
    for row in pairs.table(BASE / "counts.csv"):
        plans = cases.setdefault(row["case"], {})
        pairs.require(row["method"] not in plans, row)
        plans[row["method"]] = row
    names = set()
    for q, k in fixtures():
        n = 1 << k
        name = f"q{q}-{n:04d}"
        names.add(name)
        plans = cases[name]
        pairs.require(set(plans) == NEW | {"dense"}, name)
        prices = expected(q, k)
        sizes = set()
        for key, row in plans.items():
            fields = ("m", "k", "axes", "base", "input_limit", "known")
            pairs.require(tuple(int(row[f]) for f in fields) == (n, n, k, q, 127, 0), row)
            pairs.require(row["fp64"] == "true" and row["group"] == f"q{q}", row)
            original = "overlap" if key in ("ends", "fused") else key
            pairs.require((int(row["multiplies"]), int(row["adds"])) == prices[original], row)
            words = 0 if key == "dense" else n
            pairs.require(int(row["work_B1"]) == int(row["work_B4"]) == 8*words, row)
            if key != "dense":
                sizes.add(int(row["retained_B"]))
        pairs.require(len(sizes) == 1 and min(sizes) > 0, sizes)
    pairs.require(set(cases) == names and len(names) == 19, names)
    return cases


if __name__ == "__main__":
    cases = cases_by_name()
    if "--counts" in sys.argv:
        jobs = STUDY.roster(cases, "product")
        print("product", len(jobs), 48*sum(map(len, jobs.values())))
    else:
        if any(s.startswith("--phase") for s in sys.argv):
            raise ValueError("this study only measures products")
        sys.argv.extend(("--phase", "product"))
        STUDY.run(cases)
