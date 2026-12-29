#!/usr/bin/env python3
"""Check exact costs independently and apply the prespecified grid comparisons."""
import math
from collections import Counter
from study_report import Study, pairs

BASE = pairs.ROOT / "results" / "gridbench"
FREE = {"dense", "tensor", "implicit"}
COMPARE = {"peaks", "flex", "packed", "direct", "joint", "outer", "minops"}
GROUPS = {
    "primary": ({"outer"}, {"joint", "shared"}),
    "direct": ({"peaks", "flex", "outer"}, {"dense"}),
    "oracles": ({"peaks", "flex", "outer"}, {"tensor", "implicit"}),
    "packing": ({"packed"}, {"flex"}),
    "all": (COMPARE, COMPARE | FREE | {"interval", "shared", "blas"}),
}
STUDY = Study(BASE, "grid", (17401, 17402), "flex", COMPARE, GROUPS, FREE)


def fixtures():
    for bits in (6, 8, 10, 12):
        yield "two", [(2, 2)] * bits
        yield "three", [(2, 3)] * bits
        if bits in (8, 12):
            yield "mixed", [(2, q) for q in [2, 3, 2, 4] * (bits//4)]
        if bits != 8:
            yield "symbol", [(2, None)] * bits
    yield "unique", [(2, 2), (4, 2), (2, 4), (8, 2), (2, 2), (4, 4)]
    yield "wide", [(31, 2), (64, 3)]
    yield "wide", [(64, 2), (64, 3)]
    yield "ragged", [(2, 2), (3, 3), (2, 2), (2, 4), (3, 2), (3, 3)]
    yield "ragged", [(2, 2), (3, 3), (5, 5), (2, 2), (3, 7), (4, 11), (3, 3)]
    yield "symbol", [(2, None)] * 3 + [(3, None)] * 3


def expected(family, axes):
    n = math.prod(b for b, _ in axes)
    binary = Counter(q for b, q in axes if b == 2)
    k = sum(binary.values())
    u = binary[2] // 2
    v = 0 if family == "symbol" else sum(t//2 for q, t in binary.items() if q != 2)
    wide = [(b, q) for b, q in axes if b > 2]
    # All wide symbol-dependent factors in this roster have diagonal >= 5.
    wm = n * sum(q != 2 for _, q in wide)
    wa = sum(2*n-n//b for b, _ in wide)
    m = 2*n + wm + n*(k-binary[2])
    a = wa + n*(k-binary[2]) + (3*n//2)*binary[2]
    costs = {
        "dense": (n*n, n*(n-1)),
        "tensor": (n*(2+sum(b for b, _ in axes)), n*sum(b-1 for b, _ in axes)),
        "implicit": (m + n*binary[None], a),
        "flex": (n*(2 + 2*k + len(wide)), n*k + wa),
    }
    if k:
        costs["packed"] = costs["flex"]
    if family != "symbol":
        costs["peaks"] = costs["interval"] = (m, wa+3*n*k//2)
        if k:
            costs["direct"] = (2*n + wm + n*k, wa + n*k)
        if u+v:
            costs["joint"] = (m + 2*n*u, a - n*u)
            costs["shared"] = (m, a + n*v)
            costs["outer"] = (m + 3*n*u//2 - n*v//2,
                              a - 5*n*u//4 - n*v//4)
        if u and v:
            costs["minops"] = (m - n*v//2, a - n*v//4)
    return (n, len(axes), k, u, v), costs


def cases_by_name():
    cases = {}
    for p in pairs.table(BASE / "counts.csv"):
        plans = cases.setdefault(p["case"], {})
        pairs.require(p["method"] not in plans, p)
        plans[p["method"]] = p
    names = set()
    for family, axes in fixtures():
        metadata, costs = expected(family, axes)
        n = metadata[0]
        name = f"{family}-{n:04d}"
        names.add(name)
        plans = cases[name]
        pairs.require(set(plans) == set(costs), name)
        for m, p in plans.items():
            pairs.require(p["group"] == family and p["fp64"] == "true", p)
            fields = ("m", "axes", "binary", "ones_pairs", "other_pairs")
            pairs.require(tuple(int(p[k]) for k in fields) == metadata, p)
            pairs.require(int(p["k"]) == n and int(p["input_limit"]) == 127, p)
            pairs.require(int(p["known"]) == 2*int(m in ("tensor", "implicit")), p)
            pairs.require((int(p["multiplies"]), int(p["adds"])) == costs[m], (p, costs[m]))
            work = 0 if m == "dense" else (16 if m == "tensor" else 8)*n
            pairs.require(int(p["retained_B"]) > 0 and
                          int(p["work_B1"]) == int(p["work_B4"]) == work, p)
    pairs.require(set(cases) == names and len(cases) == 19, names)
    return cases


if __name__ == "__main__":
    STUDY.run(cases_by_name())
