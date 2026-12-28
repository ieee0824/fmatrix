"""Logical byte traffic and vector-product counts for the ARM64 dense control.

Assume SMMLA for pairs and SDOT for each singleton. These are not cycles,
wall times, or estimates of cache misses. Small fixtures are generated here.
"""
from argparse import ArgumentParser
from collections import Counter
from csv import DictWriter
from itertools import product
import os
from pathlib import Path
from random import Random
import re
import subprocess
import sys


def up(x, step):
    return (x + step - 1)//step*step


def columns(n):
    for j in range(0, n, 8):
        c = min(n-j, 8)
        yield c, 1 if c == 1 else up(c, 2)


def counts(m, k, n):
    if not (m > 0 and 0 < k <= 131071 and n > 0):
        raise ValueError("invalid shape")
    height, pitch = up(m, 8), up(k, 8)
    strips = height//8
    blocks = pitch//8
    groups = list(columns(n))
    direct = n == 1 and k == pitch
    data = height*pitch
    packed = sum(p for _, p in groups)
    right = 0 if direct else groups[0][1]*pitch
    output = 32*min(n, 8) if m % 8 else 0
    left_reads = data*len(groups)
    right_reads = strips*pitch*packed
    sdots = 4*strips*blocks*sum(c == 1 for c, p in groups)
    mm = 4*strips*blocks*sum(p//2 for c, p in groups)
    assert 16*sdots + 32*mm == data*packed
    # In a Go-built block with padding the whole destination block is
    # cleared, after which the real elements are stored again. Full
    # contiguous 2..8-column blocks are always covered by rightNEON.
    rewrite = 0
    if n != 1:
        for c, p in groups:
            rewrite += c*(k if c != p and c != n else k % 8)
    # TileLeft.MulFresh copies all rows of an odd group via an 8-row
    # scratch buffer. This is a count of explicit element accesses only.
    tile_out = sum(32*up(c, 2)*(strips if c % 2 else int(m % 8 != 0))
                   for c, _ in groups)
    tile_read = sum(4*c*(m if c % 2 else m % 8) for c, _ in groups)
    return dict(m=m, k=k, n=n, left_B=data, right_B=right, output_B=output,
                a_read_B=left_reads, b_stage_read_B=0 if direct else k*n,
                b_stage_write_B=0 if direct else pitch*packed+rewrite,
                b_kernel_read_B=right_reads, dst_write_B=4*m*n,
                tail_write_B=32*n*int(m % 8 != 0), tail_read_B=4*n*(m % 8),
                sdot=sdots, smmla=mm, tile_tail_write_B=tile_out,
                tile_tail_read_B=tile_read)


def pinned_counts(m):
    if m < 1:
        raise ValueError("invalid row count")
    q, r = divmod(m, 8)
    height = up(m, 8)
    read = 8*q+(0, 2, 2, 4, 4, 8, 8, 8)[r]
    tail = (1, 45, 45, 62, 60, 100, 101, 102)[r]
    return dict(m=m, left_B=128*height, a_read_B=128*read, b_read_B=128,
                dst_write_B=4*m, sdot=8*read, asm=10+99*q+int(q > 0 and r <= 4)+tail,
                regular_asm=134*(height//8)+8*((q > 0)+(r > 0)))


def listing(stem):
    root = Path(__file__).resolve().parents[1]
    inc = Path(subprocess.check_output(["go", "env", "GOROOT"], text=True).strip())/"pkg/include"
    env = dict(os.environ, GOARCH="arm64", GOCACHE=str(root/".local/cache-go"))
    src = root/"internal/tritdense"/(stem+"_arm64.s")
    raw = subprocess.check_output(["go", "tool", "asm", "-S", "-o", os.devnull,
                                   "-I", str(inc), str(src)], text=True, env=env)
    out = {}
    for line in raw.splitlines():
        if " STEXT " in line and out:
            break
        hit = re.match(r"\s+0x\w+ (\d+) \(.*?\)\s+(\S+)\s+(.+)", line)
        if hit and hit[2] not in ("TEXT", "FUNCDATA"):
            out[int(hit[1])] = (hit[2], hit[3].split(", "))
    return out


def dot_trace(code, rows):
    """Execute integer loop control in the assembler listing for k=128, n=1."""
    reg = {"R3": rows, "R4": 16, "R5": 4}
    seen = set()
    tally = Counter()
    cond = pc = 0
    while True:
        op, args = code[pc]
        seen.add(pc)
        pc += 4
        tally["asm"] += 1
        assert tally["asm"] < 100000
        if op == "RET":
            return tally, seen
        if op == "LSR":
            reg[args[2]] = reg[args[1]] >> int(args[0][1:])
        elif op in ("SUBS", "CMP"):
            cond = reg[args[1]]-int(args[0][1:])
            if op == "SUBS":
                reg[args[1]] = cond
        elif op in ("TBZ", "TBNZ"):
            if bool(reg[args[1]] & (1 << int(args[0][1:]))) == (op == "TBNZ"):
                pc = int(args[2])
        elif op == "CBZ":
            if reg[args[0]] == 0:
                pc = int(args[1])
        elif op.startswith("B"):
            if {"BLO": cond < 0, "BLS": cond <= 0, "BHI": cond > 0, "BNE": cond != 0}[op]:
                pc = int(args[0])
        elif op == "WORD":
            assert int(args[0][1:]) & 0xffe0fc00 == 0x4e809400
            tally["sdot"] += 1
        elif op == "VLD4R.P":
            tally["b_read_B"] += 32
        elif op == "VLD1R.P":
            tally["b_read_B"] += 8
        elif op in ("VLD1.P", "FLDPQ") or op == "FMOVQ" and "R1" in args[0]:
            tally["a_read_B"] += {"VLD1.P": 64, "FLDPQ": 32, "FMOVQ": 16}[op]
        elif op.startswith(("VST", "FMOV")):
            tally["dst_write_B"] += {"VST1.P": 32, "VST1": 4, "FMOVQ": 16, "FMOVQ.P": 16,
                                     "FMOVD": 8, "FMOVD.P": 8, "FMOVS": 4}[op]
        else:
            assert op in ("VMOVI", "MOVD", "VADD", "VADDP")


def verify_dot():
    pin, reg = listing("pinned"), listing("mul")
    reached = set()
    for m in (*range(1, 34), 127, 509, 4095, 4096, 4097):
        expected = pinned_counts(m)
        actual, seen = dot_trace(pin, m)
        reached |= seen
        for key in ("asm", "a_read_B", "b_read_B", "dst_write_B", "sdot"):
            assert actual[key] == expected[key], (m, key, actual, expected)
        regular = Counter()
        for strips in (m//8, int(m % 8 != 0)):
            if strips:
                regular.update(dot_trace(reg, strips)[0])
        assert regular["asm"] == expected["regular_asm"]
        assert regular["a_read_B"] == 128*up(m, 8)
        assert regular["b_read_B"] == 128*(up(m, 8)//8)
    assert reached == set(pin)


def verify():
    # Enumerate the groups independently. A product contributes one byte
    # of left data per depth per padded row for each right-hand group.
    for m, k, n in product((1, 7, 8, 9, 4096, 4097),
                           (1, 7, 8, 9, 127, 128, 129, 255, 256, 257),
                           range(1, 18)):
        v = counts(m, k, n)
        assert v["left_B"] >= m*k
        assert v["a_read_B"] == v["left_B"]*((n+7)//8)
        assert v["b_kernel_read_B"] >= k*n
        assert v["sdot"]*16+v["smmla"]*32 >= m*k*n
        assert v["tail_read_B"] <= v["tile_tail_read_B"]
        assert v["tail_write_B"] <= v["tile_tail_write_B"]
    # For a few small cases enumerate every signed multiply, including
    # the ignored right-hand column and the padded rows.
    rng = Random(20261228)
    for m, k, n in product((1, 7, 8, 9), (1, 8, 17), range(1, 18)):
        a = [[rng.randrange(-128, 128) for _ in range(k)] for _ in range(m)]
        b = [[rng.randrange(-128, 128) for _ in range(n)] for _ in range(k)]
        expected = [[sum(x*b[t][j] for t, x in enumerate(row))
                     for j in range(n)] for row in a]
        got = [[0]*n for _ in range(m)]
        sdots = mm = 0
        for j in range(0, n, 8):
            cols = min(8, n-j)
            for i, t in product(range(0, up(m, 8), 2), range(0, k, 8)):
                for col in range(j, j+cols, 2):
                    if cols == 1:
                        sdots += 1
                    else:
                        mm += 1
                    for r, c in product((i, i+1), (col,) if cols == 1 else (col, col+1)):
                        v = sum((a[r][x] if r < m and x < k else 0) *
                                (b[x][c] if x < k and c < n else 0) for x in range(t, t+8))
                        if r < m and c < n:
                            got[r][c] += v
                        else:
                            assert v == 0
        v = counts(m, k, n)
        assert expected == got and (v["sdot"], v["smmla"]) == (sdots, mm)


def main():
    p = ArgumentParser(description=__doc__)
    p.add_argument("shape", nargs="*", type=int, help="optional m k n")
    p.add_argument("--pinned", action="store_true", help="check and show the k=128, n=1 SDOT loops")
    args = p.parse_args()
    if len(args.shape) not in (0, 3):
        p.error("provide either no argument or m k n")
    verify()
    if args.pinned:
        if args.shape and args.shape[1:] != [128, 1]:
            p.error("pinned layout requires k=128 and n=1")
        verify_dot()
        rows = [pinned_counts(m) for m in (args.shape[:1] or (1, 2, 3, 4, 5, 6, 7, 8, 9, 509, 4096, 4097))]
    else:
        rows = [counts(*args.shape)] if args.shape else [
            counts(m, k, n) for m, k in ((7, 127), (8, 128), (4096, 128), (4097, 129))
            for n in (1, 2, 3, 4, 5, 7, 8, 9)]
    writer = DictWriter(sys.stdout, fieldnames=rows[0].keys(), lineterminator="\n")
    writer.writeheader()
    writer.writerows(rows)


if __name__ == "__main__":
    main()
