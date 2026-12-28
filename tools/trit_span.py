#!/usr/bin/env python3
"""Exhaustive one-byte proof and AArch64 instruction/traffic model.

No timing or external matrix inputs. The comparison to tileByte4 counts
its hot row loop only, not its separate right-hand preparation.
"""
import argparse
from itertools import product
import os
from pathlib import Path
import re
import subprocess


def i32(x):
    return (x + 2**31) % 2**32 - 2**31


def prefixes(p):
    return ((p + 32) >> 6, (p + 8) >> 4, (p + 2) >> 2, p)


def recover(q):
    return tuple(i32(v - (4 * q[j-1] if j else 0)) for j, v in enumerate(q))


def verify():
    seen = set()
    for a in product((-1, 0, 1), repeat=4):
        p = sum(d << (6 - 2*j) for j, d in enumerate(a))
        assert -85 <= p <= 85 and p not in seen
        seen.add(p)
        parts = prefixes(p)
        assert recover(parts) == a
        for b in range(-128, 128):
            assert recover([q*b for q in parts]) == tuple(d*b for d in a)
        for b, k in product((-128, 127), (262144, 16777184)):
            assert recover([i32(q*b*k) for q in parts]) == tuple(d*b*k for d in a)
    assert len(seen) == 81
    # Do not shift an accumulated dot product. Lost high bits cannot be recovered.
    assert i32(64*128*262144) >> 6 != 128*262144


def price(m, k):
    """Architectural instructions of spanMM including transpose and return."""
    if m <= 0 or k <= 0 or k % 32 or k > (2**31 - 1)//128:
        raise ValueError("shape")
    g = k//32
    whole, tail = divmod(m, 16)
    eight, tail = divmod(tail, 8)
    pairs, single = divmod(tail, 2)
    bodies = whole + eight + pairs + single
    kernel = (whole*(41 + 98*g) + eight*(21 + 54*g) +
              pairs*(9 + 22*g) + single*(6 + 22*g))
    left = m*k//4
    right = 4*k
    return dict(left_B=left, work_B=right, transfers_B=left+right*(2+bodies)+16*m,
                output_B=16*m, smmla=(m + single)*k//8,
                core=kernel, total=kernel+17+k//2,
                pair=(11+k//2 + whole*(40+94*g)) if m%16 == 0 else kernel+17+k//2,
                pack_front=(17 + whole*(19+79*k//16)) if whole else 0)


def audit_asm():
    """Read Go assembly listings. No executables or benchmark are generated."""
    env = dict(os.environ, GOARCH="arm64")
    include = Path(subprocess.check_output(["go", "env", "GOROOT"],
                                          text=True, env=env).strip()) / "pkg/include"
    src = Path(__file__).resolve().parents[1] / "internal/tritspan"
    functions = {}
    for file in ("span_arm64.s", "pack_arm64.s"):
        listing = subprocess.check_output([
            "go", "tool", "asm", "-p", "fmatrix/internal/tritspan",
            "-I", str(include), "-S", "-o", os.devnull, str(src/file),
        ], text=True, env=env)
        for line in listing.splitlines():
            if h := re.match(r"fmatrix/internal/tritspan[.](\w+) STEXT", line):
                name = h[1]
                functions[name] = {}
            if ins := re.match(r"\s*0x\w+\s+(\d+)\s+\(.+?\)\s+(\w+)\s*(.*)", line):
                pc, op, args = ins.groups()
                if op == "RET":
                    functions[name]["static"] = int(pc)//4 + 1
                elif op in ("BNE", "BHS", "JMP", "TBZ", "CBZ"):
                    target = int(args.split(",")[-1])
                    span = ((int(pc) + 4 - target) if target < int(pc)
                            else (target - int(pc) - 4)) // 4
                    functions[name].setdefault(op, []).append(span)

    f = functions["spanMM"]
    assert f["BNE"] == [8, 98, 54, 22, 22] and f["BHS"] == [139]
    assert f["JMP"] == [31] and f["TBZ"] == [75] and f["CBZ"] == [28]
    # At m=27,k=32 each section runs once. Add the repeated right
    # transpose plus the returning pair's CMP and BLO.
    assert f["static"] + 8 + 2 == price(27, 32)["total"]
    f = functions["pair16MM"]
    assert f["BNE"] == [8, 94, 134]
    assert f["static"] + 8 == price(16, 32)["pair"]
    f = functions["pack16"]
    assert f["BNE"] == [79, 98]
    assert f["static"] + 79 == price(16, 32)["pack_front"]


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--asm", action="store_true", help="also check Go A64 assembly loops")
    args = parser.parse_args()
    verify()
    if args.asm:
        audit_asm()
    print("m k left_B work_B transfers_B output_B smmla span_core span_total pair_total tile8_core")
    for m, k in [(16, 128), (16, 224), (16, 256), (16, 1024),
                 (7, 1024), (8, 1024), (509, 1024), (2048, 1024),
                 (8192, 1024), (131072, 1024)]:
        p = price(m, k)
        tile8_core = m//8*(56 + 22*k//16) if m % 8 == 0 else "-"
        print(m, k, *(p[i] for i in ("left_B", "work_B", "transfers_B",
                                      "output_B", "smmla", "core", "total", "pair")),
              tile8_core)


if __name__ == "__main__":
    main()
