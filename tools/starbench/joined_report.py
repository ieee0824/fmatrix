#!/usr/bin/env python3
"""Replicate the joined comparison after adding sparse Kronecker controls."""
import argparse
import math
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
from sumbench import report as pairs, window

BASE = pairs.ROOT / "results" / "joinedbench"
SEEDS = (16401, 16402)
PREFIX = "joined"
ANCHOR = "stages"
COMPARE = {"stages", "mixed", "thin", "progression", "kron"}
GROUPS = {
    "primary": ({"stages"}, {"dense", "bsr", "mixed", "cols", "rows"}),
    "structural": ({"stages"}, {"kron", "thin"}),
    "original": ({"mixed"}, {"dense", "bsr"}),
    "revised": ({"mixed"}, {"dense", "bsr", "kron", "thin", "progression"}),
    "all": (COMPARE, {"dense", "bsr", "mixed", "rows", "cols", "stages",
                       "thin", "kron", "blas", "progression"}),
}
FREE = {"dense"}


def cases_by_name():
    cases = {}
    for p in pairs.table(BASE / "counts.csv"):
        plans = cases.setdefault(p["case"], {})
        pairs.require(p["method"] not in plans, p)
        plans[p["method"]] = p
    variants = ("original", "scales", "low", "full")
    shapes = ((3, 16, 25, 71), (4, 8, 137, 479), (5, 8, 147, 599))
    pairs.require(set(cases) == {f"{v}-{k}-{b:02}" for v in variants
                                 for k, b, _, _ in shapes}, "input list")
    for v in variants:
        for k, b, x, e in shapes:
            plans = cases[f"{v}-{k}-{b:02}"]
            m = b*x
            r = b if v == "full" else 2 if b == 8 else 5
            methods = {"dense", "bsr", "mixed", "rows", "cols", "kron", "stages"}
            if r < b:
                methods.add("thin")
            if v in ("original", "scales"):
                methods.add("progression")
            known = {a+"-known" for a in methods-{"dense", "bsr", "rows", "cols"}}
            pairs.require(set(plans) == methods | known, plans)
            for name, p in plans.items():
                pairs.require(p["group"] == v and p["fp64"] == "true", p)
                pairs.require(tuple(int(p[z]) for z in ("m", "k", "tile", "rank", "edges")) ==
                              (m, m, b, r, e), p)
                pairs.require(sum(int(p["at"+str(i)]) for i in range(3)) == e, p)
                pairs.require(int(p["known"]) == int(name in known) and
                              int(p["retained_B"]) > 0 and
                              int(p["work_B4"]) == 4*int(p["work_B1"]), p)
                if name in known:
                    base = plans[name.removesuffix("-known")]
                    pairs.require(all(p[z] == base[z] for z in p if z not in ("known", "method")), p)
            def cost(name):
                return tuple(int(plans[name][z]) for z in ("multiplies", "adds"))
            pairs.require(cost("dense") == (m*m, m*(m-1)), v)
            pairs.require(cost("bsr") == (e*b*b, e*b*b-m), v)
            pairs.require(cost("kron") == (x*b*b+b*e, x*b*(b-1)+b*(e-x)), v)
            if r < b:
                pairs.require(cost("thin") == (2*b*r*x+r*e, (2*b*r-r-b)*x+r*(e-x)), v)
                pairs.require(sum(cost("stages")) <= sum(cost("thin")), v)
            else:
                pairs.require(cost("stages") == cost("mixed"), v)
            if "progression" in methods:
                pairs.require(cost("progression") == {3: (480, 1430), 4: (1232, 3561),
                                                       5: (1492, 3991)}[k], v)
    return cases


def roster(cases, phase):
    expected = {}
    for case, plans in cases.items():
        methods = {"duplicate"}
        if plans["dense"]["fp64"] == "true":
            methods.add("blas")
        if phase == "setup":
            expected[case, 0] = methods | (set(plans)-FREE)
        else:
            for n in (1, 4):
                expected[case, n] = methods | {m for m, p in plans.items() if p["known"] == "0"}
    return expected


def analyze(cases, phase, plain):
    expected = roster(cases, phase)

    def source(seed, tail=""):
        stem = f"{phase}-{seed}{tail}.csv"
        if plain:
            return pairs.ROOT / "build" / f"{PREFIX}{seed//100}-{stem}"
        return BASE / "raw" / (stem + ".gz")

    runs = [pairs.load_schedule(source(seed), phase, seed, cases, expected, 12) for seed in SEEDS]
    windows, checks = window.check([source(s, "-window") for s in SEEDS], runs, phase, SEEDS, ANCHOR)
    yield "windows", windows
    t, p, _ = pairs.summarize(cases, runs, phase, ANCHOR, COMPARE, set())
    yield "times", window.screen(t, checks)
    yield "paired", window.screen(p, checks)
    if phase == "product":
        for key, (methods, refs) in GROUPS.items():
            rows = pairs.summarize(cases, runs, phase, ANCHOR, methods, refs)[2]
            yield key, window.screen(rows, checks)


def recovery(tables):
    product = {(x["case"], x["n"], x["method"]): x for x in tables["product_times"]}
    setup = {(x["case"], x["method"]): x for x in tables["setup_times"]}
    checks = {(x["case"], x["method"], x["reference"]): x for x in tables["setup_paired"]}
    for p in tables["product_paired"]:
        c, n, a, b = (p[k] for k in ("case", "n", "method", "reference"))
        if a not in COMPARE or (c, a) not in setup or b == "blas":
            continue
        out = {k: p[k] for k in ("case", "m", "n", "method", "reference", "result")}
        st = setup[c, a]
        supported = p["result"] == "faster"
        hit = {}
        for i in ("1", "2"):
            key = "wall"+i
            delta = st[key] - (0 if b in FREE else setup[c, b][key])
            gain = product[c, n, b][key] - product[c, n, a][key]
            ok = (st["window"+i] and st["guard"+i] and st["kept"+i] >= 6 and
                  (b in FREE or checks[c, a, b]["kept"+i] >= 6))
            out["setup_check"+i] = int(ok)
            out["extra_ns"+i] = delta
            out["saved_ns"+i] = gain
            supported = supported and ok and gain > 0
            if gain > 0:
                hit[i] = max(1, math.floor(delta/gain)+1)
        out["supported"] = int(supported)
        for i in ("1", "2"):
            out["repeat"+i] = hit[i] if supported else ""
        yield out


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--out", type=Path)
    ap.add_argument("--counts", action="store_true")
    ap.add_argument("--check", action="store_true")
    ap.add_argument("--from-build", action="store_true")
    ap.add_argument("--phase", choices=("product", "setup"))
    args = ap.parse_args()
    if args.out is None:
        args.out = BASE
    cases = cases_by_name()
    if args.counts:
        for phase in ("product", "setup"):
            expected = roster(cases, phase)
            print(phase, len(expected), 48*sum(map(len, expected.values())))
        return
    tables = {}
    for phase in ("product", "setup"):
        if args.phase and phase != args.phase:
            continue
        for label, rows in analyze(cases, phase, args.from_build):
            key = phase + "_" + label
            tables[key] = rows
            pairs.emit(rows, args.out / f"{key}.csv", args.check)
    if not args.phase:
        pairs.emit(list(recovery(tables)), args.out / "recovery.csv", args.check)


if __name__ == "__main__":
    main()
