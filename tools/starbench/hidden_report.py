#!/usr/bin/env python3
"""Validate recursive counts, compare against unstructured and structural controls."""
import argparse
import math
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
from sumbench import report as pairs, window

BASE = pairs.ROOT / "results" / "hiddenbench"
SEEDS = (13701, 13702)
ORDERS = {
    "independent": (6, 8, 12, 18, 24, 36, 64),
    "wide": (18, 36, 64),
    **{g: (36, 64) for g in ("deep", "again", "signed", "rotate")},
}
DIRECT = {"dense", "unit"}
STRUCTURAL = {"full", "shallow", "shallow-full"}
COMPARE = {"tree", "reuse", "full", "shallow", "shallow-full"}


def expected_counts(b, depth, h, full):
    """One right column. Work counts words, excluding the common input and output."""
    m = b*b
    if depth == 0:
        return dict(levels=0, internal=0, leaves=1, multiplies=m*m, adds=m*(m-1),
                    transfers=0, corrections=0, work_B=0)
    if depth == 1:
        child = dict(internal=0, leaves=1, transfers=0, corrections=0,
                     multiplies=b*b, work_B=0)
    else:
        d = math.isqrt(b)
        pairs.require(d*d == b, b)
        child = expected_counts(d, depth-1, 1, full)
    corrections = 0 if full else 2*m*h
    cost = b**3 if full else 2*m-4*b+corrections
    mult = 2*b*child["multiplies"]+cost
    return dict(levels=depth, internal=1+2*b*child["internal"], leaves=2*b*child["leaves"],
                transfers=4*b+2*b*child["transfers"],
                corrections=corrections+2*b*child["corrections"],
                work_B=8*(m//2+b)+child["work_B"], multiplies=mult,
                adds=mult-m-(2*m*(2**depth-1) if full else 0))


def cases_by_name():
    cases = {}
    for row in pairs.table(BASE / "counts.csv"):
        plans = cases.setdefault(row["case"], {})
        pairs.require(row["method"] not in plans, row)
        plans[row["method"]] = row
    pairs.require(set(cases) == {f"{g}-{b:02}" for g, bs in ORDERS.items() for b in bs}, "examples")
    for case, plans in cases.items():
        group, suffix = case.split("-")
        b = int(suffix)
        m = b*b
        h = (b//2-1)//3 if group == "wide" else 1
        depth = 0 if group == "rotate" else 1 if group in {"independent", "wide"} else 2
        height = int(plans["dense"]["row_abs"])
        lim = min(127, (1 << 53)//height)
        pairs.require(height > 0 and lim > 0, case)
        names = {"dense", "tree"}
        if lim == 1:
            names.add("unit")
        if depth:
            names.add("full")
        if depth == 2:
            names.update({"shallow", "shallow-full"})
        if group in {"deep", "again"}:
            names.add("reuse")
        pairs.require(set(plans) == names, case)
        for name, row in plans.items():
            pairs.require(row["group"] == group and int(row["tile"]) == b and
                          int(row["m"]) == int(row["k"]) == m and
                          int(row["row_abs"]) == height and int(row["input_limit"]) == lim, row)
            saved = int(row["saved"])
            if name == "reuse":
                pairs.require(saved == {36: 720, 64: 2048}[b] and int(row["shared"]) > 0, row)
            else:
                pairs.require(saved == int(row["shared"]) == 0, row)
            if name in DIRECT:
                pairs.require(int(row["multiplies"]) == (0 if name == "unit" else m*m) and
                              int(row["adds"]) == m*(m-1) and int(row["retained_B"]) >= 8*m*m and
                              int(row["work_B"]) == (8*m if name == "unit" else 0), row)
                continue
            levels = 1 if name.startswith("shallow") else depth
            expected = expected_counts(b, levels, h, name.endswith("full"))
            expected["multiplies"] -= saved
            pairs.require(all(int(row[k]) == v for k, v in expected.items()), (row, expected))
            pairs.require(int(row["retained_B"]) > 0, row)
        if group in {"again", "rotate", "signed"}:
            pairs.require(height == int(cases[f"deep-{b}"]["dense"]["row_abs"]), case)
    return cases


def roster(cases, phase):
    expected = {}
    for case, plans in cases.items():
        methods = {"tree", "duplicate", "blas"}
        if phase == "setup":
            if "full" in plans:
                methods.add("known")
            if "shallow" in plans:
                methods.add("shallow")
            if int(plans["tree"]["m"]) <= 1296 or case.startswith("deep-"):
                methods.add("votes")
            expected[case, 0] = methods
        else:
            for n in (1, 4):
                expected[case, n] = methods | set(plans)
    return expected


def analyze(cases, phase, plain):
    expected = roster(cases, phase)

    def source(seed, tail=""):
        stem = f"{phase}-{seed}{tail}.csv"
        if plain:
            return pairs.ROOT / "build" / f"hidden{seed//100}-{stem}"
        return BASE / "raw" / (stem + ".gz")

    runs = [pairs.load_schedule(source(seed), phase, seed, cases, expected, 12) for seed in SEEDS]
    windows, checks = window.check([source(s, "-window") for s in SEEDS], runs, phase, SEEDS, "tree")
    yield "windows", windows
    t, p, _ = pairs.summarize(cases, runs, phase, "tree", COMPARE if phase == "product" else {"tree"}, set())
    yield "times", window.screen(t, checks)
    yield "paired", window.screen(p, checks)
    if phase == "product":
        for key, refs in (("primary", DIRECT), ("structural", STRUCTURAL),
                          ("all", DIRECT | STRUCTURAL | {"reuse", "blas"})):
            rows = pairs.summarize(cases, runs, phase, "tree", {"tree"}, refs)[2]
            yield key, window.screen(rows, checks)


def recovery(tables):
    product = {(x["case"], x["n"], x["method"]): x for x in tables["product_times"]}
    setup = {(x["case"], x["method"]): x for x in tables["setup_times"]}
    paired = {(x["case"], x["reference"]): x for x in tables["setup_paired"] if x["method"] == "tree"}
    for pair in tables["product_paired"]:
        ref = pair["reference"]
        if pair["method"] != "tree" or ref not in DIRECT | {"shallow"}:
            continue
        case, n = pair["case"], pair["n"]
        # Known axes pay refit only. Do not infer setup for reuse/full.
        for kind in ("tree", "known"):
            if (case, kind) not in setup or (kind == "known" and ref == "shallow"):
                continue
            out = {k: pair[k] for k in ("case", "m", "n", "method", "reference", "result")}
            out["setup"] = kind
            st = setup[case, kind]
            report = pair["result"] == "faster"
            repeats = {}
            for i in ("1", "2"):
                key = "wall" + i
                dt = st[key] - (0 if ref in DIRECT else setup[case, ref][key])
                gain = product[case, n, ref][key] - product[case, n, "tree"][key]
                ok = (st["window"+i] and st["guard"+i] and st["kept"+i] >= 6 and
                      (ref in DIRECT or paired[case, ref]["kept"+i] >= 6))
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
