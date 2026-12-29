#!/usr/bin/env python3
"""Check mixed-rank counts and rebuild all timing decisions."""
import argparse
import math
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
from sumbench import report as pairs, window

BASE = pairs.ROOT / "results" / "rankbench"
SEEDS = (11401, 11402)
REPEAT = (12401, 12402)
EXAMPLES = {f"two-{b:02}" for b in (7, 9, 11, 15, 23, 31)} | {
    "vary-15", "vary-31", "permuted-15", "permuted-31", "trap-15", "noise-31"}
DIRECT = {"dense", "bsr"}
ONE = {"rows", "cols"}
ONE_ALL = ONE | {"rows-nz", "cols-nz"}
PLANS = DIRECT | ONE_ALL | {"blocks", "greedy", "probe", "cut", "cut-nz"}


def cases_by_name():
    cases = {}
    for row in pairs.table(BASE / "counts.csv"):
        plans = cases.setdefault(row["case"], {})
        pairs.require(row["method"] not in plans, row)
        plans[row["method"]] = row
    pairs.require(set(cases) == EXAMPLES, "examples")
    for case, plans in cases.items():
        pairs.require(set(plans) == PLANS, case)
        group, suffix = case.split("-")
        b = int(suffix)
        m = b * b
        for name, p in plans.items():
            pairs.require(p["group"] == group and int(p["tile"]) == b and
                          int(p["m"]) == int(p["k"]) == m, p)
            pairs.require(p["fp64"] == ("false" if case in {"two-31", "permuted-31"} else "true"), p)
            if name != "blocks":
                pairs.require(int(p["adds"]) == int(p["multiplies"]) - m, p)
            if name in DIRECT:
                pairs.require(int(p["multiplies"]) == m*m, p)
            if name not in DIRECT | {"blocks"}:
                pairs.require(p["work_B1"] == p["work_B4"], p)
        x = plans["cut"]
        if group in {"two", "vary"}:
            cost = 2*m*(3*b-4)
            for name in ("cut", "cut-nz", "probe"):
                row = plans[name]
                pairs.require(row["same_mask"] == "true" and
                              int(row["multiplies"]) == cost and int(row["work_B1"]) == 16 and
                              int(row["rank"]) == int(row["witness"]) == 4*m and
                              int(row["fallbacks"]) == 0, row)
            pairs.require(int(x["cut_bound"]) == cost, x)
        if group == "two":
            pairs.require(int(plans["blocks"]["types"]) == m and
                          int(plans["rows-nz"]["multiplies"]) == m*(m+5*b-6)//2 and
                          int(plans["cols-nz"]["multiplies"]) == m*(m+7*b-10)//2, case)
        if group in {"permuted", "noise"}:
            pairs.require(int(x["multiplies"]) == m*m, x)
        if group == "trap":
            pairs.require(int(x["multiplies"]) == 3*b**3-3*m+b and
                          int(plans["probe"]["multiplies"]) == m*m, x)
    return cases


def analyze(cases, phase, plain, base, seeds):
    expected = {}
    for case, plans in cases.items():
        methods = PLANS | {"duplicate"}
        if plans["dense"]["fp64"] == "true":
            methods.add("blas")
        if phase == "setup":
            methods.remove("dense")
        for n in ((0,) if phase == "setup" else (1, 4)):
            expected[case, n] = methods

    def source(seed, tail=""):
        stem = f"{phase}-{seed}{tail}.csv"
        if plain:
            return pairs.ROOT / "build" / f"rank{seed//100}-{stem}"
        return base / "raw" / (stem + ".gz")

    runs = [pairs.load_schedule(source(seed), phase, seed, cases, expected, 12) for seed in seeds]
    windows, checks = window.check([source(s, "-window") for s in seeds], runs, phase, seeds, "cut")
    yield "windows", windows
    t, p, b = pairs.summarize(cases, runs, phase, "cut", {"cut"}, DIRECT | ONE_ALL)
    yield "times", window.screen(t, checks)
    yield "paired", window.screen(p, checks)
    if phase == "product":
        yield "primary", window.screen(b, checks)
        for key, controls in (("direct", DIRECT), ("one", ONE), ("one_all", ONE_ALL)):
            items = pairs.summarize(cases, runs, phase, "cut", {"cut"}, controls)[2]
            yield key, window.screen(items, checks)


def recovery(tables):
    product = {(x["case"], x["n"], x["method"]): x for x in tables["product_times"]}
    setup = {(x["case"], x["method"]): x for x in tables["setup_times"]}
    paired = {(x["case"], x["reference"]): x for x in tables["setup_paired"] if x["method"] == "cut"}
    for pair in tables["product_paired"]:
        ref = pair["reference"]
        if pair["method"] != "cut" or ref in {"duplicate", "blas"}:
            continue
        case, n = pair["case"], pair["n"]
        out = {k: pair[k] for k in ("case", "m", "n", "method", "reference", "result")}
        st = setup[case, "cut"]
        report = pair["result"] == "faster"
        repeats = {}
        for i in ("1", "2"):
            key = "wall" + i
            dt = st[key] - (0 if ref == "dense" else setup[case, ref][key])
            gain = product[case, n, ref][key] - product[case, n, "cut"][key]
            ok = (st["window"+i] and st["guard"+i] and st["kept"+i] >= 6 and
                  (ref == "dense" or paired[case, ref]["kept"+i] >= 6))
            out["setup_check"+i] = int(ok)
            out["extra_ns"+i] = dt
            out["saved_ns"+i] = gain
            report = report and ok and gain > 0
            if gain > 0:
                repeats[i] = max(1, math.floor(dt / gain) + 1)
        out["supported"] = int(report)
        for i in ("1", "2"):
            out["repeat"+i] = repeats[i] if report else ""
        yield out


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--out", type=Path)
    ap.add_argument("--replicate", action="store_true", help="Check only the two predeclared replication runs")
    ap.add_argument("--check", action="store_true")
    ap.add_argument("--from-build", action="store_true")
    ap.add_argument("--phase", choices=("product", "setup"))
    args = ap.parse_args()
    base, seeds = (BASE / "repeat", REPEAT) if args.replicate else (BASE, SEEDS)
    if args.out is None:
        args.out = base
    cases = cases_by_name()
    tables = {}
    for phase in ("product", "setup"):
        if args.phase and phase != args.phase:
            continue
        for label, rows in analyze(cases, phase, args.from_build, base, seeds):
            key = phase + "_" + label
            tables[key] = rows
            pairs.emit(rows, args.out / f"{key}.csv", args.check)
    if not args.phase:
        pairs.emit(list(recovery(tables)), args.out / "recovery.csv", args.check)


if __name__ == "__main__":
    main()
