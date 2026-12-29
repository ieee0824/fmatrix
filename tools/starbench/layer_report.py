#!/usr/bin/env python3
"""Independent prices, dimensions and comparison groups for layer kernels."""
from math import comb
from study_report import Study, pairs

BASE = pairs.ROOT / "results" / "layerbench"
FREE = {"dense", "stream", "cube", "trim"}
PRIMARY = {"three", "split"}
CONTROLS = {"subset", "two", "degree", "dual", "pairs", "pruned"}
COMPARE = PRIMARY | CONTROLS | {"redirect", "radial"}
GROUPS = {
    "primary": (PRIMARY, CONTROLS),
    "copies": ({"redirect"}, {"split"}),
    "general": ({"radial"}, {"subset"}),
    "direct": (PRIMARY | {"subset", "redirect"}, {"dense", "blas"}),
    "prior": (PRIMARY, CONTROLS | {"stream", "cube", "trim"}),
    "all": (PRIMARY | {"redirect", "subset"}, COMPARE | FREE | {"blas"}),
}
STUDY = Study(BASE, "layer", (25601, 25602), "subset", COMPARE, GROUPS, FREE)


def fixtures():
    for k in (5, 8, 16, 32, 65):
        yield k, 2, 2, 0
    yield 16, 2, 2, 840
    for r in range(3, 8):
        yield 2*r, r, 2, 0
    yield 8, 4, 2, 490
    yield 12, 6, 2, 924
    for q in (3, 4, 0, -1):
        for r in range(4, 7):
            yield 2*r, r, q, 0


def weights(q, r):
    if q > 0:
        return [q**j for j in range(r+1)]
    w = [1, 9, 15, 3, 11, 5, 13, 7][:r+1]
    if q < 0:
        w[-1] = 2
    return w


def expected(k, r, q, extra):
    n = comb(k, r)
    m = n + extra
    low = sum(comb(k, j) for j in range(r))
    # Reconstruct binomial coefficients directly, without a difference table.
    w = weights(q, r)
    d = [sum((-1)**(j-i)*comb(j, i)*w[r-i] for i in range(j+1))
         for j in range(r+1)]
    general = sum(comb(k, j) for j, coeff in enumerate(d) if coeff != 1)
    costs = {"dense": (m*m, m*(m-1), 0)}

    def put(name, mult, add, words):
        costs[name] = (2*m+mult, extra+add, 8*words)

    t = (2*(k-r)+1)*low
    put("subset", low if q == 2 else general, t, n+low)
    put("stream", low if q == 2 else general, t, n+low+2*(r+1)+comb(r+2, 2))
    if q > 0:
        put("radial", general, t, n+low)
    if r == 2:
        for j, method in enumerate(("degree", "two", "three"), 1):
            put(method, k, 4*n+k-2*j, n+k)
        return costs
    dual = [sum((-1)**(j-i)*comb(j, i)*w[i] for i in range(j+1))
            for j in range(r+1)]
    put("dual", sum(comb(k, j) for j, a in enumerate(dual) if a != 1), t, n+low)
    if q > 0:
        put("cube", (q != 2)*k*(1 << (k-1)), k << k, 1 << k)
    count = [comb(k-1, r-1-u) for u in range(r)]
    half = sum(count)
    a, b, c = count[:3]
    tail = sum(count[3:])
    joint = 2*(2*r+1)*(half-a)
    pruned = joint - (2*a-2+b)
    if q == 2:
        put("trim", 0, (k+2)*(1 << k)-2*(k+1)*n, 1 << k)
        mult = b+2*c+4*tail
        add = joint+3*a+b+3*c+2*tail
        put("pairs", mult, add, 2*half)
        put("pruned", mult+a, add-2*b-a+2, 2*half)
        for name in ("split", "redirect"):
            put(name, b+c+2*tail, pruned+5*a, 2*half)
    else:
        adj = int((w[0] ^ w[-1]) & 1)
        put("pairs", 4*half-3*b, joint+2*half-b, 2*half)
        put("pruned", 4*half-3*b, pruned+2*a+2*(half-b), 2*half)
        put("split", 2*half-b+adj*a, pruned+(4+adj)*a, 2*half)
    return costs


def cases_by_name():
    cases = {}
    for row in pairs.table(BASE / "counts.csv"):
        methods = cases.setdefault(row["case"], {})
        pairs.require(row["method"] not in methods, row)
        methods[row["method"]] = row
    names = set()
    for k, r, q, extra in fixtures():
        group = "edges" if r == 2 else {0: "odd", -1: "repair"}.get(q, f"center{q}")
        name = f"{group}-{k:02d}-{extra:04d}"
        names.add(name)
        methods = cases[name]
        costs = expected(k, r, q, extra)
        pairs.require(set(methods) == set(costs), name)
        m = comb(k, r)+extra
        for key, row in methods.items():
            pairs.require(row["group"] == group and row["fp64"] == "true", row)
            actual = tuple(int(row[j]) for j in ("m", "k", "points", "weight", "base", "extra", "input_limit"))
            pairs.require(actual == (m, m, k, r, q, extra, 127), row)
            pairs.require(int(row["known"]) == 2*int(key in FREE-{"dense"}), row)
            flags = tuple(int(row[j]) for j in ("multiplies", "adds", "work_B1"))
            pairs.require(flags == costs[key], (name, key, flags, costs[key]))
            pairs.require(row["work_B4"] == row["work_B1"] and int(row["retained_B"]) > 0, row)
        sets = ({"degree", "two", "three"}, {"pairs", "pruned", "split", "redirect"})
        for same in sets:
            pairs.require(len({methods[z]["retained_B"] for z in same & set(methods)}) <= 1, name)
    pairs.require(set(cases) == names and len(names) == 25, names)
    return cases


if __name__ == "__main__":
    STUDY.run(cases_by_name())
