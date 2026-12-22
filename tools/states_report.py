"""Check exact outputs and count identities, report all predeclared pairs."""
import argparse
import csv
import re
from pathlib import Path

from residual_report import audit, save
from single import collect, ratio_stats


SUITES = "small,medium,large,shape,prior,controls,forced,early,late,portable"
COMPARISONS = {
    "diff": ("blas", "raw-rle", "raw-left"),
    "states": ("blas", "diff", "state-left", "raw-rle"),
    "ties": ("blas", "states", "diff", "raw-rle"),
    "center": ("blas", "states", "ties"),
    "modal": ("blas", "diff", "states", "ties", "center", "raw-rle",
              "raw-left", "state-left", "signs", "sets"),
    "signs": ("blas",),
    "sets": ("blas", "signs"),
    "diff-first": ("blas",),
    "states-first": ("blas", "diff-first"),
    "ties-first": ("blas", "states-first"),
    "center-first": ("blas", "states-first"),
    "modal-first": ("blas", "diff-first", "states-first", "ties-first",
                    "center-first", "sets-first", "modal"),
    "sets-first": ("blas",),
}


def check(key, group):
    case = key[0]
    pulse = re.fullmatch(r"pulse(\d+):(\d+)", case)
    for v in group.values():
        for name, r in v.items():
            if float(r["max_abs"]) != 0 or float(r["max_scaled"]) != 0:
                raise ValueError("output mismatch")
            base = name.removesuffix("-first")
            if base in ("diff", "states", "ties", "center", "modal", "sets"):
                if r["fp_exact"] != "true" or int(r["fallback_columns"]) != 0:
                    raise ValueError("missing arithmetic proof")
            if base != name and base in v:
                for field in ("products", "input_bytes", "scratch_bytes", "retained_bytes"):
                    if r[field] != v[base][field]:
                        raise ValueError("rebuild changed plan")
            if not pulse:
                continue
            d, q = map(int, pulse.groups())
            count = int(r["products"])
            if base == "diff" and not 4*q*d*d <= count <= q*(2*d+1)**2:
                raise ValueError("predecessor bounds")
            if base in ("states", "ties", "center", "modal"):
                if count != q*(d+1)**2 or int(r["input_bytes"]) != 8*(2*q*(d+1)+2*q+1):
                    raise ValueError("pulse optimum")
        if "states" in v:
            best = int(v["states"]["products"])
            if "ties" in v and best != int(v["ties"]["products"]):
                raise ValueError("tie policy changed the optimum")
            if "diff" in v and not best <= int(v["diff"]["products"]) <= 4*best:
                raise ValueError("factor-four bound")
            for name in ("center", "modal"):
                if name in v and best > int(v[name]["products"]):
                    raise ValueError("restricted optimum improved the unrestricted one")


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("directory", type=Path)
    ap.add_argument("--suites", default=SUITES)
    ap.add_argument("--seed", default="20261229")
    ap.add_argument("--pairs", type=int, default=10)
    args = ap.parse_args()
    ratios, health = [], []
    for suite in args.suites.split(","):
        with (args.directory/(suite+".csv")).open(newline="", encoding="utf8") as f:
            groups = collect(csv.DictReader(f))
        for key, group in groups.items():
            if key[1] != args.seed or len(group) != 2*args.pairs:
                raise ValueError("unexpected run")
            check(key, group)
            health.append(audit(suite, key, group))
            methods = group[0, 0]
            for name, refs in COMPARISONS.items():
                if name not in methods:
                    continue
                for ref in refs:
                    if ref in methods:
                        stats = ratio_stats(group, name, ref)
                        ratios.append(dict(suite=suite, case=key[0], **stats))
    save(args.directory/"paired.csv", ratios)
    save(args.directory/"audit.csv", health)


if __name__ == "__main__":
    main()
