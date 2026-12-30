#!/usr/bin/env python3
"""Require all propagation and representative-table baselines."""
import argparse
from pathlib import Path
import sys

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
from starbench.study_report import Study, pairs

BLAS = {"blas", "blas32"}
STATIC = {"flat", "dense"}
CONTROLS = STATIC | {"csc", "cscdiff", "ddc4zero"}
FLOW = {"positive", "ready", "guarded", "immediate", "deferred", "credit", "static", "lazy", "memo", "direct"}
TABLE = {"raw", "primitive", "majority", "repliteral", "reptable"}
OTHER = {"positive", "ready", "ready4", "flat", "dense"}


def fixtures(fragile):
    if fragile:
        return {f"pooled-{d}-flip{h}": ("pooled", d, d, d)
                for d in (64, 256, 1024) for h in (0, 4, 8) if d == 64 or h != 4}
    shapes = {}
    for label in ("fork-plus", "fork-minus"):
        shapes[label] = ("fork", 256, 512, 1)
    for label in ("ready-empty", "ready-arrived"):
        shapes[label] = ("ready", 512, 512, 1)
    shapes["opposite"] = ("opposite", 511, 512, 1)
    for label in ("reuse-shared", "reuse-distinct"):
        shapes[label] = ("reuse", 510, 512, 1)
    for label in ("groups-all", "groups-eight", "groups-scaled"):
        shapes[label] = ("groups", 4096, 128, 1)
    return shapes


def audit(rows, shapes, expected):
    cases = {name: {} for name in shapes}
    for r in rows:
        name, method = r["case"], r["method"]
        pairs.require(name in shapes and method not in cases[name], r)
        pairs.require((r["group"], int(r["m"]), int(r["k"]), int(r["n"])) == shapes[name], r)
        pairs.require(r["batch"] == ("true" if method in BLAS else "false") and r["cap"] == "0", r)
        cases[name][method] = r
    for name, group in cases.items():
        pairs.require(group.keys() == expected, (name, group.keys()))
    return cases


class Products(Study):
    def roster(self, cases, phase):
        pairs.require(phase == "product", phase)
        return {(c, int(r["dense"]["n"])): set(r) | {"duplicate"} for c, r in cases.items()}


def design(fragile):
    if fragile:
        prefix, seeds = "fragile", (55201, 55202)
        compare = TABLE | (OTHER - {"dense"})
        methods = TABLE | OTHER | BLAS
        groups = {
            "primary": ({"reptable"}, (OTHER | TABLE) - {"repliteral", "reptable"}),
            "local": ({"reptable"}, {"repliteral"}),
            "literal": ({"repliteral"}, (OTHER | TABLE) - {"repliteral", "reptable"}),
            "mode": ({"ready"}, {"positive"}),
            "layout": ({"ready4"}, {"ready"}),
            "static": ({"flat"}, {"ready4"}),
            "reference": ({"reptable", "repliteral", "majority"}, BLAS),
            "all": ({"reptable", "repliteral"}, methods),
        }
    else:
        prefix, seeds = "flow", (55101, 55102)
        compare = FLOW | {"flat"}
        methods = FLOW | CONTROLS | BLAS
        groups = {
            "primary": ({"positive"}, CONTROLS),
            "alternative": (FLOW - {"positive"}, CONTROLS),
            "lazy": ({"lazy"}, {"positive"}),
            "share": ({"direct", "memo"}, {"lazy"}),
            "mode": ({"ready"}, {"positive"}),
            "baseline": ({"positive"}, {"guarded", "immediate"}),
            "static": ({"flat"}, {"static"}),
            "reference": ({"positive", "ready", "direct", "memo"}, BLAS),
            "all": ({"flat", "positive", "ready", "direct", "memo"}, methods),
        }
    base = pairs.ROOT / "results" / (prefix + "bench")
    return Products(base, prefix, seeds, "positive", compare, groups, set()), methods


def main():
    p = argparse.ArgumentParser()
    p.add_argument("--fragile", action="store_true")
    p.add_argument("--check", action="store_true")
    p.add_argument("--counts", action="store_true")
    p.add_argument("--from-build", action="store_true")
    p.add_argument("--out", type=Path)
    p.add_argument("--audit", type=Path)
    args = p.parse_args()
    study, expected = design(args.fragile)
    cases = audit(pairs.table(args.audit or study.base / "audit.csv"), fixtures(args.fragile), expected)
    roster = study.roster(cases, "product")
    n = len(roster)
    count = 48 * sum(map(len, roster.values()))
    pairs.require((n, count) == ((7, 4368) if args.fragile else (10, 8640)), (n, count))
    print(study.prefix, n, "jobs", count, "observations")
    if not args.counts:
        for name, rows in study.analyze(cases, "product", args.from_build):
            pairs.emit(rows, (args.out or study.base) / f"product_{name}.csv", args.check)


if __name__ == "__main__":
    main()
