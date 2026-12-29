#!/usr/bin/env python3
"""Audit the wide radix-28 readers, excluding the common transpose and row tail."""
import argparse
from collections import Counter
from itertools import product
import os
from pathlib import Path
import re
from struct import iter_unpack
from subprocess import check_output

from armprobe.report import require

ROOT = Path(__file__).resolve().parents[1]
SRC = ROOT/"internal/tritcarry"
STEPS = {True: {4: 65, 6: 87, 8: 110}, False: {4: 73, 6: 95, 8: 115}}
# Per-octet projections, in accumulator order P, B, C, T, A.
PROJECTION = ((1, -3, 9, 28, 84), (84, 4, -12, 0, 0),
              (-28, 84, 4, 0, 0), (0, 0, 0, 16, 48), (-3, 9, -27, -84, 4))
DIGITS = list(product((-1, 0, 1), repeat=5))


def price(m, k, n, table):
    """One call covering m//10 full blocks. The last 1..9 rows are external."""
    if m < 1 or k < 128 or k > 65408 or k % 128 or n not in (4, 6, 8):
        raise ValueError("shape")
    groups, tail = divmod(m, 10)
    q, u = n//2, k//32
    octets = groups*k//8
    total = (8+2*int(table)) + groups*(11+18*q+STEPS[table][n]*u) if groups else 0
    return dict(total=total, left=groups*2*k+tail*k//4, table=n*k if groups else 0,
                lut=64 if table and groups else 0, a_read=2*groups*k,
                b_read=groups*n*k, write=40*groups*n, mac=5*q*octets,
                a_load=groups*u*(4 if table and n == 8 else 1),
                b_load=groups*u*(2 if n == 4 else 4),
                vmul=2*octets+q*groups, vmul_byte=2*octets,
                vmls=octets+2*q*groups, vmls_byte=octets, vmla=3*q*groups,
                tbl=octets if table else 0, urshr=octets if table else 0,
                ssra=0 if table else octets, srshr=0 if table else 2*octets)


def s8(x):
    return (x+128) % 256-128


def dot(a, b):
    return sum(x*y for x, y in zip(a, b))


def signed_table():
    text = (SRC/"radix28.go").read_text()
    data = re.search(r"var\s+table28\s*=\s*\[64\]int8\s*{([^}]+)}", text)
    require(data is not None, "Go table")
    actual = tuple(int(v) for v in re.findall(r"-?\d+", data[1]))
    positive = tuple(16*((i+3)//7) for i in range(32))
    expected = positive+(0,)+tuple(-x for x in positive[:0:-1])
    require(actual == expected, "table entries")
    return actual


def scalar_check(lut):
    """Check all 243 valid bytes and the signed, post-accumulation inverse."""
    inputs = set()
    outside = set()
    for digits in DIGITS:
        p, b, c, t, a = (dot(row, digits) for row in PROJECTION)
        require(p not in inputs and -125 <= p <= 125, "packing")
        inputs.add(p)
        index = ((p & 255)+2) >> 2
        require(index != 32, "unreachable table hole")
        if index >= 64:
            outside.add(p)
        by_table = lut[index] if index < 64 else 0
        h = (p+2) >> 2
        h += h >> 3
        by_shift = ((h+4) >> 3) << 4
        require(t == by_table == by_shift, "T projection")
        require(a == s8(-3*p) and c == s8(t-28*p) and b == s8(-3*c), "byte projections")
        z = 4*p-7*t
        require((z+3*b, b+3*c, c+7*z, a+3*p) ==
                tuple(256*digits[i] for i in (0, 1, 2, 4)), "numerators")
        require(t//16-3*digits[4] == digits[3], "fourth digit")
    require(outside == {-2, -1}, "table overrun indices")
    require(65408*128*256 < 2**31 and 65536*128*256 == 2**31, "signed limits")


def machine_code():
    inc = Path(check_output(["go", "env", "GOROOT"], text=True).strip())/"pkg/include"
    listing = check_output(["go", "tool", "asm", "-p", "fmatrix/internal/tritcarry",
                            "-I", str(inc), "-I", str(SRC), "-S", "-o", os.devnull,
                            str(SRC/"radix28w_arm64.s")],
                           text=True, env=dict(os.environ, GOARCH="arm64"))
    result = {}
    for line in listing.splitlines():
        match = re.match(r"\S+[.](lookup|shift)28x([468]) STEXT ", line)
        if match:
            key = (int(match[2]), match[1] == "lookup")
            require(key not in result, "duplicate symbol")
            result[key] = bytearray()
        raw = re.match(r"^\s*0x([0-9a-f]+) ((?:[\da-f]{2} ){4,16})", line)
        if raw:
            require(len(result[key]) == int(raw[1], 16), "listing gap")
            result[key].extend(bytes.fromhex(raw[2]))
    require(set(result) == set(product((4, 6, 8), (False, True))), "symbols")
    return {k: [x for x, in iter_unpack("<I", raw)] for k, raw in result.items()}


def check_body(n, table, code, lut):
    """Track every byte register as a length-243 vector and label each K slice.

    Four successive inner octets and all right column pairs are independent.
    SMMLA must see each (slice, pair, projection) exactly once. This also
    verifies that no operation uses a stale value from the previous loop.
    """
    q = n//2
    target = [tuple(dot(row, x) for x in DIGITS) for row in PROJECTION]
    reg = {}
    hits = Counter()
    counts = Counter()
    r_index = l_index = 0
    for ins in code:
        d, x, y = ins & 31, (ins >> 5) & 31, (ins >> 16) & 31
        op = ins & 0xffe0fc00
        if ins in (0x4cdf2030, 0x4cdf203c, 0x3cc10434):
            count = 1 if ins == 0x3cc10434 else 4
            for j in range(count):
                reg[d+j] = ("left", l_index, target[0])
                l_index += 1
            counts["a_load"] += 1
            continue
        if ins in (0x4cdf20b6, 0x4cdf60b6):
            for j in range(3 if ins == 0x4cdf60b6 else 4):
                reg[d+j] = ("right", r_index//q, r_index % q)
                r_index += 1
            counts["b_load"] += 1
            continue
        if op == 0x4e80a400:  # SMMLA
            group, pair = divmod(d, q)
            _, octet, left = reg[x]
            require(reg[x][0] == "left" and group < 5 and left == target[group],
                    "wrong projection or accumulator")
            require(reg[y] == ("right", octet, pair), "wrong right vector")
            hits[octet, pair, group] += 1
            counts["mac"] += 1
            continue
        require(d >= 5*q and d not in (26, 27) and (not table or d < 28),
                "byte op overwrote a live accumulator or constant")
        src = y if op == 0x4e006000 else x
        kind, octet, a = reg[src]
        require(kind == "left", "source byte vector")
        if op == 0x4e209c00:  # MUL .16B
            require(y == 26, "negative-three multiplier")
            values = tuple(s8(-3*p) for p in a)
            counts["vmul_byte"] += 1
        elif op == 0x6e209400:  # MLS .16B
            require(y == 27 and reg[d][:2] == ("left", octet), "T - 28P")
            values = tuple(s8(t-28*p) for p, t in zip(a, reg[d][2]))
            counts["vmls_byte"] += 1
        elif op == 0x6f002400:  # URSHR #2
            require(y == 14, "unsigned shift amount")
            values = tuple(((v & 255)+2) >> 2 for v in a)
            counts["urshr"] += 1
        elif op == 0x4e006000:  # TBL4
            require(table and x == 28, "table range")
            values = tuple(lut[idx] if idx < 64 else 0 for idx in a)
            counts["tbl"] += 1
        elif op == 0x4f002400:  # SRSHR
            require(y in (13, 14), "signed shift amount")
            shift = 16-y
            values = tuple((v+(1 << (shift-1))) >> shift for v in a)
            counts["srshr"] += 1
        elif op == 0x4f001400:  # SSRA #3
            require(x == d and y == 13, "SSRA arguments")
            values = tuple(s8(v+(v >> 3)) for v in a)
            counts["ssra"] += 1
        elif op == 0x4f005400:  # SHL #4
            require(y == 12, "SHL amount")
            values = tuple(s8(v << 4) for v in a)
        else:
            raise AssertionError(f"unhandled body instruction {ins:#x}")
        reg[d] = ("left", octet, values)
    require(l_index == 4 and r_index == 4*q, "load counts")
    require(hits == Counter(product(range(4), range(q), range(5))), "octets or duplicates")
    predicted = price(10, 128, n, table)
    for key in ("mac", "vmul_byte", "vmls_byte", "a_load", "b_load", "urshr", "tbl", "ssra", "srshr"):
        require(counts[key]*4 == predicted[key], f"cost {key}")


def check_recovery(n, code):
    """Follow the inverse exactly as linear forms in five independent row sums.

    Each final arithmetic right shift must divide integer coefficients
    exactly, and its operand must fit the signed lane at maximum depth.
    Earlier additions and products can be interpreted modulo 2**32.
    """
    q = n//2
    require(code[:2] == [0x4f000478, 0x4f0004f9], "MOVI 3,7")
    a = {row*q+j: tuple(v if i == j else 0 for i in range(q) for v in coeff)
         for row, coeff in enumerate(PROJECTION) for j in range(q)}
    for ins in code[2:-5]:
        d, x, y = ins & 31, (ins >> 5) & 31, (ins >> 16) & 31
        op = ins & 0xffe0fc00
        require(d not in (24, 25, 26, 27, 28, 29, 30, 31), "constant clobber")
        if op == 0x4f205400:  # SHL #2
            require(y == 2, "Z shift")
            a[d] = tuple(v*4 for v in a[x])
        elif op == 0x4ea08400:  # ADD
            a[d] = tuple(v+w for v, w in zip(a[x], a[y]))
        elif op in (0x4ea09400, 0x6ea09400, 0x4ea09c00):  # MLA, MLS, MUL
            factor = {24: 3, 25: 7}[y]
            if op == 0x6ea09400:
                factor = -factor
            base = (0,)*(5*q) if op == 0x4ea09c00 else a[d]
            a[d] = tuple(v+factor*w for v, w in zip(base, a[x]))
        elif op == 0x4f200400:  # SSHR
            require(y in (24, 28), "signed shift")
            div = 1 << (32-y)
            require(all(v % div == 0 for v in a[x]), "nonintegral shift")
            require(sum(map(abs, a[x]))*128*65408 < 2**31, "wrapped shift")
            a[d] = tuple(v//div for v in a[x])
        else:
            raise AssertionError(f"unhandled inverse instruction {ins:#x}")
    store = {2: 0x4c9f8c00, 3: 0x4c9f4c00, 4: 0x4c9f0c00}[q]
    require(code[-5:] == [store+j*q for j in range(5)], "store layout")
    for d in range(5*q):
        row, pair = divmod(d, q)
        require(a[d] == tuple(int(j == pair*5+row) for j in range(5*q)), "wrong decoded row")


def check_words(n, table, words, lut):
    q = n//2
    end = words.index(0xd65f03c0)
    require(all(v == 0 for v in words[end+1:]), "after RET")
    loops = []
    for pc, ins in enumerate(words[:end]):
        if ins & 0xff00001f == 0x54000001:  # B.NE
            offset = (ins >> 5) & 0x7ffff
            require(offset >= 1 << 18, "forward loop")
            loops.append((pc+offset-(1 << 19), pc))
    ((start, inner), (outer, finish)) = loops
    setup = [0xf94007e0, 0xf9400be1, 0xf9400fe2, 0xf94013e3,
             0xf94017e4, 0x4f07e7ba, 0x4f00e79b]
    if table:
        setup.extend((0xf9401be7, 0x4c4020fc))
    require(words[:outer] == setup and finish+1 == end, "entry")
    require(words[outer:outer+2] == [0xaa0203e5, 0xd345fc86], "right reset")
    require(words[outer+2:start] == [0x4f00e400+j for j in range(5*q)], "clear")
    require(words[inner-1] == 0xf10004c6 and words[finish-1] == 0xf1000463, "loop counters")
    require(inner+1-start == STEPS[table][n], "step cost")
    require(finish-outer-inner+start == 11+18*q, "row cost")
    check_body(n, table, words[start:inner-1], lut)
    check_recovery(n, words[inner+1:finish-1])
    return end+1


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--asm", action="store_true", help="assemble and audit the six readers")
    args = parser.parse_args()
    lut = signed_table()
    scalar_check(lut)
    if args.asm:
        for (n, table), words in machine_code().items():
            count = check_words(n, table, words, lut)
            print("lookup" if table else "shift", n, count, "static instructions through RET")
    from trit_wide_five import price as half87
    print("m k n lookup_core shift_core half87_core lookup_left_loads shift_left_loads")
    for m, k, n in product((10, 80), (128, 1024), (4, 6, 8)):
        a, b, c = price(m, k, n, True), price(m, k, n, False), half87(m, k, n)
        for key in ("mac", "left", "table", "write", "a_read", "b_read", "b_load"):
            require(a[key] == b[key] == c[key], key)
        print(m, k, n, a["total"], b["total"], c["total"], a["a_load"], b["a_load"])


if __name__ == "__main__":
    main()
