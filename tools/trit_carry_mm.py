#!/usr/bin/env python3
"""Check the negative-byte carry reader and model its two SMMLA paths.

The dynamic instruction count covers the assembly function, including the
fresh right transpose, through RET. The public Go wrapper and 1..9-row
vector remainder are outside that count. No benchmark or input data needed.
"""
import argparse
from collections import Counter
from itertools import product
import os
from pathlib import Path
import re
import subprocess


def s8(x):
    return (x + 128) % 256 - 128


def s32(x):
    return (x + 2**31) % 2**32 - 2**31


def verify():
    seen = set()
    for digits in product((-1, 0, 1), repeat=5):
        x = sum(3**(4-i)*a for i, a in enumerate(digits))
        q = -((256*x + 121)//243)
        assert -127 <= q <= 127 and q not in seen
        seen.add(q)
        assert q == 127 - (256*(x+121)+6)//243
        p = [s8(q*c) for c in (1, 3, 9, 27, 81, 243)]
        via9 = [q, s8(q*3)]
        for j in range(2, 6):
            via9.append(s8(via9[j-2]*9))
        assert p == via9
        for b in range(-128, 128):
            u = [a*b for a in p]
            for j, a in enumerate(digits):
                assert u[j+1] - 3*u[j] == 256*a*b
        for b in (-128, 127):
            u = [s32(a*b*65408) for a in p]
            for j, a in enumerate(digits):
                assert s32(u[j+1] - 3*u[j]) >> 8 == a*b*65408
    assert len(seen) == 243
    # k=65536, a=-1, b=-128 is the first failing worst case.
    assert s32(65536*128*256) >> 8 == -65536*128


def price(m, k, n):
    """Whole plan storage, mmBlocks-only work and a separate tail count."""
    if m < 1 or not 128 <= k <= 65408 or k % 128 or n not in (2, 4):
        raise ValueError("shape")
    blocks, tail = divmod(m, 10)
    pairs, single = divmod(blocks, 2)
    g = k // 32
    if n == 2:
        total = 18 + 6*k//16 + pairs*(44 + 93*g) + single*(21 + 48*g)
    else:
        total = 13 + 8*k//16 + 2*(pairs > 0) + pairs*(82 + 150*g) + single*(45 + 73*g)
    work = n*k if blocks else 0
    return dict(left_B=2*k*blocks+tail*k//4, work_B=work,
                core_left_B=2*k*blocks, transpose_B=2*work,
                core_right_B=(pairs+single)*work, core_dst_B=40*n*blocks,
                # Each 128-depth panel after the first writes temporary
                # output, then reads it and the old destination and adds.
                tail_rows=tail, tail_dst_B=4*n*tail*(1+4*(k//128-1)),
                smmla=6*(n//2)*blocks*(k//8), byte_mul=5*blocks*(k//8),
                core_total=total if blocks else 0)


def listing():
    env = dict(os.environ, GOARCH="arm64")
    include = Path(subprocess.check_output(["go", "env", "GOROOT"],
                                          text=True, env=env).strip()) / "pkg/include"
    src = Path(__file__).resolve().parents[1] / "internal/tritcarry/mm_arm64.s"
    text = subprocess.check_output(["go", "tool", "asm", "-p", "fmatrix/internal/tritcarry",
                                    "-I", str(include), "-S", "-o", os.devnull, str(src)],
                                   text=True, env=env)
    functions = {}
    for line in text.splitlines():
        if name := re.match(r"fmatrix/internal/tritcarry[.]carry([24]) STEXT", line):
            out = functions[int(name[1])] = {}
        if match := re.match(r"\s*0x\w+\s+(\d+)\s+\(.+?\)\s+(\w+(?:[.]P)?)\s*(.*)", line):
            pc, op, args = match.groups()
            if op not in ("TEXT", "FUNCDATA", "PCDATA"):
                out[int(pc)//4] = (op, args)
    return functions


def audit():
    # Use the assembler's branch offsets to simulate only the integer
    # control flow. Register contents for arithmetic are checked by Go.
    functions = listing()
    assert set(functions) == {2, 4}
    for n, ops in functions.items():
        for op, args in ops.values():
            if op == "WORD":
                word = int(args.strip("$"), 0)
                assert word & 0xffe0fc00 == 0x4e80a400
        for m, k in product((10, 20, 30, 40, 50), (128, 384, 1024)):
            counts = Counter()
            blocks = m//10
            pc = 0
            while True:
                op, args = ops[pc]
                counts[op] += 1
                pc += 1
                if op == "RET":
                    break
                if op == "LSR":
                    shift = int(args.split(",")[0].strip("$"))
                    counter = k >> shift
                if op == "SUBS":
                    counter -= 1
                    assert counter >= 0
                if op == "SUB":
                    blocks -= 2
                    assert blocks >= 0
                if ((op == "BNE" and counter) or (op == "BLO" and blocks < 2) or
                        (op == "BHS" and blocks >= 2) or (op == "CBZ" and blocks == 0)):
                    pc = int(args.split(",")[-1])//4
            p = price(m, k, n)
            assert sum(counts.values()) == p["core_total"]
            assert counts["VMUL"] == p["byte_mul"]
            assert counts["WORD"] == p["smmla"]
            assert counts["VMLS"] == counts["VSSHR"] == m*n//4


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--asm", action="store_true", help="also audit the assembled control flow")
    args = parser.parse_args()
    verify()
    if args.asm:
        audit()
    keys = ("left_B", "work_B", "core_right_B", "core_dst_B", "tail_dst_B",
            "smmla", "byte_mul", "core_total")
    print("m k n", *keys)
    for n in (2, 4):
        for m, k in ((9, 128), (10, 128), (20, 128), (10, 1024), (20, 1024),
                     (21, 1024), (509, 1024), (30, 65408)):
            p = price(m, k, n)
            print(m, k, n, *(p[key] for key in keys))


if __name__ == "__main__":
    main()
