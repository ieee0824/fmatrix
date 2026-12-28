#!/usr/bin/env python3
"""Verify the P84 machine words and compare with the P87 carry reader."""
import argparse
import os
from pathlib import Path
import re
import struct
import subprocess

from trit_wide_five import half, price as price87, s8


def price(m, k, n):
    data = price87(m, k, n)
    groups = m//10
    steps = groups*(k//32)
    shots = 4*steps
    data["total"] += int(groups > 0) + (steps if n == 8 else 0)
    data["a_load"] += steps if n == 8 else 0
    data.update(vmul=2*shots, vmla=shots+n*groups, vmls=shots+3*(n//2)*groups,
                shadd_byte=shots, shsub_byte=shots, sshr_byte=shots,
                shadd_int=(n//2)*groups, shsub_int=(n//2)*groups)
    return data


def machine_code():
    env = dict(os.environ, GOARCH="arm64")
    include = Path(subprocess.check_output(["go", "env", "GOROOT"],
                                          text=True, env=env).strip()) / "pkg/include"
    src = Path(__file__).resolve().parents[1]/"internal/tritcarry/wide_short_arm64.s"
    listing = subprocess.check_output(["go", "tool", "asm", "-p", "fmatrix/internal/tritcarry",
                                       "-S", "-I", str(include), "-o", os.devnull, str(src)],
                                      text=True, env=env)
    funcs = {}
    for line in listing.splitlines():
        if match := re.match(r"fmatrix/internal/tritcarry[.]short([468]) STEXT", line):
            raw = funcs[int(match[1])] = bytearray()
        if match := re.match(r"\s*0x([\da-f]+) ((?:[\da-f]{2} ){16})", line):
            assert len(raw) == int(match[1], 16)
            raw.extend(bytes.fromhex(match[2]))
    assert set(funcs) == {4, 6, 8}
    return {n: struct.unpack("<%dI" % (len(v)//4), v) for n, v in funcs.items()}


def check_words(n, code):
    """Propagate five symbolic coefficients per depth octet and column pair."""
    q = n//2
    end = code.index(0xd65f03c0)
    loops = []
    for pc, word in enumerate(code[:end]):
        if word & 0xff00001f == 0x54000001:
            displacement = (word >> 5) & 0x7ffff
            assert displacement >= 1 << 18
            loops.append((pc+displacement-(1 << 19), pc))
    (inner, jump), (outer, finish) = loops
    assert code[:8] == (0xf94007e0, 0xf9400be1, 0xf9400fe2, 0xf94013e3,
                        0xf94017e4, 0xb24007e7, 0x4f07e7be, 0x4f02e6bf)
    mult = 22 if n == 8 else 17
    assert code[8] == 0x4f02e660 + mult
    assert code[outer:outer+2] == (0xaa0203e5, 0xd345fc86)
    assert code[outer+2:inner] == tuple(0x4f00e400+d for d in range(5*q))
    assert code[jump-1] == 0xf10004c6 and code[finish-1] == 0xf1000463
    assert code[jump+1] == 0x4e040cfa
    for m, k in ((10, 128), (30, 1024), (20, 65408)):
        count = (end+1 + (m//10-1)*(finish-outer+1) +
                 (m//10)*(k//32-1)*(jump-inner+1))
        assert count == price(m, k, n)["total"]

    zcount, wcount, macs = 0, 0, 0
    reg = {d: [0]*(20*q) for d in range(5*q)}
    right = {}
    constants = {30: -3, 31: 85, mult: 83}
    depth = {}
    for word in code[inner:jump-1]:
        d, a, b = word&31, (word>>5)&31, (word>>16)&31
        op = word & 0xffe0fc00
        if word in (0x4cdf2034, 0xacc15434):
            assert (word == 0xacc15434) == (n == 8)
            for j in range(2 if n == 8 else 4):
                reg[d+j] = [0]*(zcount*5)+[1, 3, 9, 27, 84]+[0]*((3-zcount)*5)
                depth[d+j] = 0
                zcount += 1
            continue
        if word in (0x4cdf20b8, 0x4cdf60b8):
            assert (word == 0x4cdf60b8) == (n == 6)
            for j in range(3 if n == 6 else 4):
                right[d+j] = divmod(wcount, q)
                wcount += 1
            continue
        if op == 0x4e80a400:  # SMMLA
            t, pair = right[b]
            assert d < 5*q and d%q == pair
            assert all(not x or j//5 == t for j, x in enumerate(reg[a]))
            assert depth[a] == (0, 1, 5, 5, 1)[d//q]
            for j, x in enumerate(reg[a]):
                reg[d][20*pair+j] += x
            macs += 1
            continue
        if op == 0x4e209c00:  # MUL
            reg[d] = [s8(x*constants[b]) for x in reg[a]]
            depth[d] = depth[a]+1
        elif op in (0x4e200400, 0x4e202400):  # SHADD, SHSUB
            reg[d] = half(reg[a], reg[b] if op == 0x4e200400 else [-x for x in reg[b]])
            depth[d] = max(depth[a], depth[b])+1
        elif word & 0xfffffc00 == 0x4f0e0400:  # SSHR #2
            assert all(x % 4 == 0 for x in reg[a])
            reg[d] = [x//4 for x in reg[a]]
            depth[d] = depth[a]+1
        elif op in (0x4e209400, 0x6e209400):  # MLA, MLS
            sign = 1 if op == 0x4e209400 else -1
            reg[d] = [s8(y+sign*constants[b]*x) for x, y in zip(reg[a], reg[d])]
            depth[d] = max(depth[a], depth[d])+1
        else:
            raise AssertionError(hex(word))
        assert sum(abs(x) for x in reg[d]) <= 127
    assert zcount == 4 and wcount == 4*q and macs == 20*q
    for word in code[jump+2:finish-6]:
        d, a, b = word&31, (word>>5)&31, (word>>16)&31
        op = word & 0xffe0fc00
        if op in (0x4ea00400, 0x4ea02400):
            reg[d] = half(reg[a], reg[b] if op == 0x4ea00400 else [-x for x in reg[b]])
        elif op == 0x6ea08400:  # SUB
            reg[d] = [x-y for x, y in zip(reg[a], reg[b])]
        elif op in (0x4ea09400, 0x6ea09400):  # MLA, MLS
            assert b == 26
            scale = 3 if op == 0x4ea09400 else -3
            reg[d] = [v+scale*x for v, x in zip(reg[d], reg[a])]
        elif word & 0xfffffc00 in (0x4f380400, 0x4f3e0400):
            scale = 256 if word & 0xfffffc00 == 0x4f380400 else 4
            assert all(x % scale == 0 for x in reg[a])
            reg[d] = [x//scale for x in reg[a]]
        else:
            raise AssertionError(hex(word))
    store = {2: 0x4c9f8c00, 3: 0x4c9f4c00, 4: 0x4c9f0c00}[q]
    assert code[finish-6:finish-1] == tuple(store+j*q for j in range(5))
    for d in range(5*q):
        row, pair = divmod(d, q)
        assert reg[d] == [int(j//20 == pair and j%5 == row) for j in range(20*q)]
    return end + 1


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--asm", action="store_true")
    args = parser.parse_args()
    if args.asm:
        for n, code in machine_code().items():
            print("checked short%d, %d instructions through RET" % (n, check_words(n, code)))
    print("m k n P84 P87 delta")
    for m in (10, 80):
        for k in (128, 1024):
            for n in (4, 6, 8):
                new = price(m, k, n)["total"]
                old = price87(m, k, n)["total"]
                print(m, k, n, new, old, new-old)


if __name__ == "__main__":
    main()
