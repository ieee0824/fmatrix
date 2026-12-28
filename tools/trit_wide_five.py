#!/usr/bin/env python3
"""Audit the five-projection AArch64 kernels without timing or hardware.

Count the complete ten-row blocks only. The two schemes share the same
right transpose and tail implementation, outside these assembly routines.
"""
import argparse
from collections import Counter
import os
from pathlib import Path
import re
import struct
import subprocess


def price(m, k, n):
    if m < 1 or k < 128 or k > 65408 or k%128 or n not in (4, 6, 8):
        raise ValueError("shape")
    groups, tail = divmod(m, 10)
    q = n//2
    step = {4: 73, 6: 95, 8: 115}[n]
    octets = groups*(k//8)
    total = 9+groups*(10+20*q+step*(k//32)) if groups else 0
    return dict(total=total, a_read=2*k*groups, b_read=n*k*groups,
                write=40*n*groups, mac=5*q*octets, vmul=3*octets,
                a_load=groups*(k//32), b_load=groups*(k//32)*(2 if n == 4 else 4),
                vmls=2*q*groups+octets, vmla=3*q*groups,
                vmls_byte=octets, shadd_byte=3*octets, shadd_int=3*q*groups,
                left=2*k*groups+tail*k//4, table=k*n if groups else 0)


def machine_code():
    """Extract only the hex bytes in the Go assembler listing."""
    env = dict(os.environ, GOARCH="arm64")
    include = Path(subprocess.check_output(["go", "env", "GOROOT"],
                                          text=True, env=env).strip()) / "pkg/include"
    src = Path(__file__).resolve().parents[1]/"internal/tritcarry/wide_five_arm64.s"
    listing = subprocess.check_output(["go", "tool", "asm", "-S", "-o", os.devnull,
                                       "-p", "fmatrix/internal/tritcarry",
                                       "-I", str(include), str(src)], text=True, env=env)
    funcs = {}
    for line in listing.splitlines():
        if m := re.match(r"fmatrix/internal/tritcarry[.]five([468]) STEXT", line):
            raw = funcs[int(m[1])] = bytearray()
        if m := re.match(r"\s*0x([\da-f]+) ((?:[\da-f]{2} ){16})", line):
            assert len(raw) == int(m[1], 16)
            raw.extend(bytes.fromhex(m[2]))
    assert set(funcs) == {4, 6, 8}
    return {n: struct.unpack("<%dI" % (len(v)//4), v) for n, v in funcs.items()}


def s8(v):
    return (v + 128) % 256 - 128


def half(a, b):
    assert len(a) == len(b)
    assert all((x+y)%2 == 0 for x, y in zip(a, b))
    return [(x+y)//2 for x, y in zip(a, b)]


def check_words(n, code):
    """Symbolically execute one unrolled 32-depth loop and its epilogue.

    Label the four 8-depth slices independently. Byte registers have
    five integer coefficients for each slice. After SMMLA, additionally
    distinguish the n/2 right pairs. Thus a swapped register or a missing
    multiply is visible even if the instruction count stays the same.
    """
    q = n//2
    end = code.index(0xd65f03c0)  # RET
    loops = []
    for pc, word in enumerate(code[:end]):
        if word & 0xff00001f == 0x54000001:  # B.NE
            offset = (word >> 5) & 0x7ffff
            assert offset >= 1 << 18
            loops.append((pc + offset - (1 << 19), pc))
    ((start, inner_end), (outer, finish)) = loops
    assert inner_end-start+1 == {4: 73, 6: 95, 8: 115}[n]
    assert finish-outer+1 == 10+20*q+inner_end-start+1
    assert end+1-(finish-outer+1) == 9
    assert code[:8] == (0xf94007e0, 0xf9400be1, 0xf9400fe2, 0xf94013e3,
                        0xf94017e4, 0xb24007e7, 0x4f07e7be, 0x4f02e6bf)
    assert code[outer:outer+2] == (0xaa0203e5, 0xd345fc86)
    assert code[inner_end-1] == 0xf10004c6
    assert code[finish-1] == 0xf1000463
    assert code[outer+2:start] == tuple(0x4f00e400 + j for j in range(5*q))
    assert code[inner_end+1] == 0x4e040cfa  # DUP V26.4S,W7
    counts = Counter()
    reg = {d: [0]*(20*q) for d in range(5*q)}
    right = {}
    constants = {30: -3, 31: 85}
    rcount = 0
    for word in code[start:inner_end-1]:
        d, a, b = word&31, (word>>5)&31, (word>>16)&31
        op = word & 0xffe0fc00
        counts[op] += 1
        if word == 0x4cdf2034:  # LD1 V20..23, [X1], #64
            for j in range(4):
                reg[20+j] = [0]*(j*5)+[1, 3, 9, 27, 87]+[0]*((3-j)*5)
            continue
        if word in (0x4cdf20b8, 0x4cdf60b8):
            for j in range(3 if n == 6 else 4):
                right[d+j] = divmod(rcount, q)
                rcount += 1
            continue
        if op == 0x4e80a400:  # SMMLA
            slice_id, column_pair = right[b]
            assert d < 5*q and sum(abs(v) for v in reg[a]) <= 127
            assert all(not v or j//5 == slice_id for j, v in enumerate(reg[a]))
            for j, v in enumerate(reg[a]):
                reg[d][column_pair*20+j] += v
            continue
        if op == 0x4e209c00:  # MUL .16B
            reg[d] = [s8(x*constants[b]) for x in reg[a]]
        elif op == 0x4e200400:  # SHADD .16B
            reg[d] = half(reg[a], reg[b])
        elif op == 0x6e209400:  # MLS .16B
            reg[d] = [s8(y-constants[b]*x) for x, y in zip(reg[a], reg[d])]
        else:
            raise AssertionError(hex(word))
        assert sum(abs(x) for x in reg[d]) <= 127
    assert rcount == 4*q
    assert [counts[op] for op in (0x4e80a400, 0x4e209c00, 0x4e200400, 0x6e209400)] == [20*q, 12, 12, 4]

    for word in code[inner_end+2:finish-6]:
        d, a, b = word&31, (word>>5)&31, (word>>16)&31
        op = word & 0xffe0fc00
        if op == 0x4ea00400:  # SHADD .4S
            reg[d] = half(reg[a], reg[b])
        elif op == 0x6ea08400:  # SUB .4S
            reg[d] = [x-y for x, y in zip(reg[a], reg[b])]
        elif op in (0x4ea09400, 0x6ea09400):  # MLA/MLS .4S
            assert b == 26
            factor = 3 if op == 0x4ea09400 else -3
            reg[d] = [v+factor*x for v, x in zip(reg[d], reg[a])]
        elif word & 0xfffffc00 == 0x4f380400:  # SSHR .4S, #8
            assert all(x % 256 == 0 for x in reg[a])
            reg[d] = [x//256 for x in reg[a]]
        else:
            raise AssertionError(hex(word))
    store = {2: 0x4c9f8c00, 3: 0x4c9f4c00, 4: 0x4c9f0c00}[q]
    assert code[finish-6:finish-1] == tuple(store + j*q for j in range(5))
    for d in range(5*q):
        row, pair = divmod(d, q)
        assert reg[d] == [int(j//20 == pair and j%5 == row) for j in range(20*q)]
    return end+1


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--asm", action="store_true", help="audit generated AArch64 code")
    args = parser.parse_args()
    if args.asm:
        for n, code in machine_code().items():
            print("checked five%d, %d static instructions through RET" % (n, check_words(n, code)))
    from trit_wide_six import price as six_price

    print("m k n five_core six_core delta delta_equal_left_loads")
    for m in (10, 80):
        for k in (128, 1024):
            for n in (4, 6, 8):
                f, s = price(m, k, n), six_price(m, k, n)
                for key in ("a_read", "b_read", "write", "left", "table"):
                    assert f[key] == s[key]
                delta = f["total"]-s["total"]
                same = delta+s["a_load"]-f["a_load"]
                print(m, k, n, f["total"], s["total"], delta, same)


if __name__ == "__main__":
    main()
