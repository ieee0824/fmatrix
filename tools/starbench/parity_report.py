#!/usr/bin/env python3
"""Check arithmetic and storage before comparing parity-grid schedules."""
from study_report import Study, pairs

BASE = pairs.ROOT / "results" / "paritybench"
FREE = {"dense", "natural"}
NEW = {"axis", "pair", "overlap"}
TABLES = {"flex", "packed", "plain", "dictionary"}
COMPARE = NEW | {"plain", "dictionary"}
GROUPS = {
    "primary": ({"overlap"}, {"pair", "axis"}),
    "recovered": (NEW, TABLES),
    "prior": (NEW, {"flex", "packed", "natural"}),
    "sharing": ({"dictionary"}, {"plain"}),
    "direct": (NEW | {"plain"}, {"dense", "blas"}),
    "all": (NEW, TABLES | NEW | FREE | {"blas"}),
}
STUDY = Study(BASE, "parity", (21101, 21102), "axis", COMPARE, GROUPS, FREE)


def fixtures():
    for q, sizes in ((2, range(4, 13)), (3, [5, 8, 9, 10, 12]),
                     (4, [6, 9, 10]), (257, [6, 8])):
        for k in sizes:
            yield q, k


def expected(q, k):
    n = 1 << k
    m = 2*n + (q > 2)*k*n//2
    return {
        "dense": (n*n, n*(n-1)),
        "natural": (m, k*n),
        "axis": (m, k*n),
        "pair": (m, k*n-(k//2)*n//4),
        "overlap": (m, (3*k+1)*n//4),
        **{method: (2*n*(1+k), k*n) for method in TABLES},
    }


def cases_by_name():
    cases = {}
    for r in pairs.table(BASE / "counts.csv"):
        plans = cases.setdefault(r["case"], {})
        pairs.require(r["method"] not in plans, r)
        plans[r["method"]] = r
    names = set()
    for q, k in fixtures():
        n = 1 << k
        name = f"q{q}-{n:04d}"
        names.add(name)
        plans = cases[name]
        prices = expected(q, k)
        pairs.require(set(plans) == set(prices), name)
        for m, p in plans.items():
            pairs.require(p["group"] == f"q{q}" and p["fp64"] == "true", p)
            fields = ("m", "k", "base", "axes", "input_limit")
            pairs.require(tuple(int(p[key]) for key in fields) == (n, n, q, k, 127), p)
            pairs.require(int(p["known"]) == 2*int(m == "natural"), p)
            pairs.require((int(p["multiplies"]), int(p["adds"])) == prices[m], (p, prices[m]))
            work = 0 if m == "dense" else 8*(n + 2*int(m in ("plain", "dictionary")))
            pairs.require(int(p["retained_B"]) > 0 and
                          int(p["work_B1"]) == int(p["work_B4"]) == work, p)
        size = {m: int(p["retained_B"]) for m, p in plans.items()}
        pairs.require(len({size[m] for m in NEW}) == 1, size)
        # The min-plus oracle predicts the distinct tables after row-first
        # normalization. Base four can introduce a third (2,2) edge.
        tables = int(plans["dense"]["tables"])
        pairs.require(all(int(p["tables"]) == tables for p in plans.values()), name)
        pairs.require(tables == (3 if q == 4 else 2)*k, name)
        saving = k*(16*n-n//2) - 32*tables
        pairs.require(size["plain"] - size["dictionary"] == saving, size)
    pairs.require(set(cases) == names and len(names) == 19, names)
    return cases


if __name__ == "__main__":
    STUDY.run(cases_by_name())
