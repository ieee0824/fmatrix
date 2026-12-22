"""Validate full cycles, byte budgets, paired scheduling and exact integer checks."""
import argparse
import csv
from pathlib import Path
import re

from residual_report import audit, save
from single import collect, ratio_stats

SUITES = "vector,large,short,columns,edges,portable"
REFS = {
    "prefix": ("scaled", "shift", "expand", "bytes", "blas", "sgemm", "serial", "right8"),
    "fresh": ("scaled", "shift", "expand", "bytes", "blas", "sgemm", "prefix", "tail"),
    "scaled": ("bytes", "shift", "expand"),
    "bytes": ("blas",),
    "right8": ("bytes", "blas"),
    "sgemm": ("blas",),
}


def check(key, group, simd):
    pattern = r"(\d+)x(\d+)x(\d+)-w([1248])a([1248])@(\d+)"
    m, k, n, left, right, count = map(int, re.fullmatch(pattern, key[0]).groups())
    if k * 2**(left+right-2) > 2**24:
        raise ValueError("FP32 bound exceeded")
    padded = (k+15)//16*16
    for methods in group.values():
        for name, r in methods.items():
            if simd is not None and r["dot_available"] != simd:
                raise ValueError("mismatched processor features")
            if (int(r["left_width"]), int(r["right_width"])) != (left, right):
                raise ValueError("wrong input width")
            if int(r["rights"]) != count or int(r["reps"]) != count * int(r["cycles"]):
                raise ValueError("incomplete cycle")
            if int(r["macs"]) != m*k*n or float(r["max_abs"]) or float(r["max_scaled"]):
                raise ValueError("incorrect product")
            a = (m+7)//8*padded*left + 4*m
            b = (n*right+7)//8*padded + 4*n
            scratch = 0
            if name in ("blas", "sgemm", "gemm-at", "gemm-bt", "gemm-tt", "gemm-64", "gemm-256", "gemm-512",
                        "gemv-cols", "gemv-bt", "gemv-pack", "gemv-tpack"):
                a, b = 4*m*k, 4*k*n
                if name in ("gemv-pack", "gemv-tpack"):
                    scratch = 4*m
            elif name == "bytes":
                a, b = (m+7)//8*padded*8+4*m, padded*n+4*n
            elif name in ("fresh", "tail"):
                if n != 1:
                    raise ValueError("fresh vector with multiple columns")
                b = k
            elif name in ("shift", "scaled", "expand"):
                if m%8 or left != 4 or right != 8:
                    raise ValueError("wrong shape for control")
                a = m*padded//2
                if name == "expand":
                    scratch = m*padded
            elif name == "right8":
                b = padded*n+4*n
            elif name.removesuffix("-fresh") in ("tile", "tilebytes", "tilescaled"):
                if (left, right) != (4, 8) or r.get("i8mm_available") not in ("true", "false"):
                    raise ValueError("unexpected tile fixture")
                pitch = (k+7)//8*8
                width = 8 if name.startswith("tilebytes") else 4
                a, b = (m+7)//8*width*pitch, ((n+1)//2*2)*(pitch+4)
                if name.endswith("-fresh"):
                    b, scratch = k*n, b
            elif name not in ("serial", "prefix"):
                raise ValueError("unknown method "+name)
            reported = tuple(int(r[q]) for q in ("left_bytes", "right_bytes", "scratch_bytes",
                                                   "input_bytes", "retained_bytes"))
            if reported != (a, b, scratch, a+b, a+count*b):
                raise ValueError((name, reported, (a,b,scratch)))


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("directory", type=Path)
    ap.add_argument("--suites", default=SUITES)
    ap.add_argument("--seed", default="20261231")
    ap.add_argument("--pairs", type=int, default=12)
    ap.add_argument("--native-dot", choices=("true", "false"))
    args = ap.parse_args()
    ratios, health = [], []
    for suite in args.suites.split(","):
        with (args.directory/(suite+".csv")).open(newline="", encoding="utf8") as f:
            groups = collect(csv.DictReader(f))
        for key, group in groups.items():
            if key[1] != args.seed or len(group) != 2*args.pairs:
                raise ValueError("unexpected run")
            check(key, group, "false" if suite.startswith("portable") else args.native_dot)
            health.append(audit(suite, key, group))
            methods = group[0, 0]
            for name, refs in REFS.items():
                if name not in methods:
                    continue
                for ref in refs:
                    if ref not in methods:
                        continue
                    z = ratio_stats(group, name, ref)
                    row = methods[name]
                    ratios.append(dict(suite=suite, case=key[0], **z,
                                       left_bytes=row["left_bytes"], right_bytes=row["right_bytes"],
                                       gmacc_s=1/z["ns_per_mac"], dot_available=row["dot_available"]))
    save(args.directory/"paired.csv", ratios)
    save(args.directory/"audit.csv", health)


if __name__ == "__main__":
    main()
