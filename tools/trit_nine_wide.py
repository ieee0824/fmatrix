#!/usr/bin/env python3
"""Verify ternary nine-by-two coding and the A64 four-column kernel."""
import argparse
from collections import Counter
from itertools import product
import os
from pathlib import Path
import re
from struct import iter_unpack
from subprocess import check_output
from tempfile import TemporaryDirectory

from armprobe.report import require

ROOT = Path(__file__).resolve().parents[1]
SRC = ROOT / "internal/tritcarry"
KMAX = 65408
# Absolute sums below 128 let us reduce byte coefficients individually.
# The order also labels the nine pairs of SMMLA destination registers.
PROJECTION = dict(
    P=(1, -3, -9, -64, 0, 0, 0, 0, 18),
    W=(84, 4, 12, 0, 0, 0, 0, 0, -24),
    V=(28, -84, 4, 0, 0, 0, 0, 0, -8),
    U=(4, -12, -36, 0, 0, 0, 0, 0, 72),
    Q=(0, 0, 0, 0, 2, -10, -28, -86, 1),
    H=(0, 0, 0, 0, 54, -14, 12, -18, 27),
    S=(0, 0, 0, 0, 18, -90, 4, -6, 9),
    R=(0, 0, 0, 0, 6, -30, -84, -2, 3),
    I=(4, -12, -36, 0, 0, 0, 0, 0, -56),
)


def price(m, k, n=4):
    """Count complete 18-row groups. Left storage includes the unpriced tail.

    total follows the wide radix-28 convention and excludes the transpose.
    with_right adds one transpose, still excluding the last 1..17 rows.
    """
    if m < 1 or not 128 <= k <= KMAX or k % 128 or n != 4:
        raise ValueError("shape")
    g, r = divmod(m, 18)
    u = k//32
    scan = 11 + g*(79+106*u) if g else 0
    right = 4 + 34*(k//128) if g else 0
    return dict(total=scan, scan=scan, right=right, with_right=scan+right,
                left=4*g*k+r*k//4, table=4*k if g else 0, tail=r,
                a_read=4*g*k, b_read=4*g*k, write=18*16*g, mac=72*g*u,
                a_load=2*g*u, b_load=2*g*u, vmul_byte=20*g*u,
                vmla_byte=4*g*u, vshl_byte=4*g*u)


def s8(x):
    return (x+128) % 256-128


def s32(x):
    return (x+2**31) % 2**32-2**31


def scalar_check():
    seen = set()
    overflow = False
    for digits in product((-1, 0, 1), repeat=9):
        values = tuple(sum(x*c for x, c in zip(digits, row)) for row in PROJECTION.values())
        p, w, v, u, q, h, s, r, i = values
        require((p, q) not in seen, "duplicate code")
        seen.add((p, q))
        require((u, v, w, r, s, h, i) == tuple(map(s8, (4*p, 28*p, 3*v, 3*q, 9*q, 27*q,
                                                          u+128*q))), "projection")
        require(u-i == 128*digits[-1], "shared trit")
        for b in (1, -128*KMAX, 127*KMAX):
            p, w, v, u, q, h, s, r, i = (x*b for x in values)
            d = u-i
            x = r-q-s+5*h
            overflow |= s32(x) != x
            out = ((3*(w+84) >> 8) + (u >> 8), s32(w+84-3*v) >> 8,
                   s32(v-3*u-4*i) >> 8, s32(u-4*p) >> 8, s32(s32(x)-d) >> 8,
                   s32(h-3*s) >> 8, s32(s-3*r) >> 8, s32(r-3*q) >> 8, d >> 7)
            require(out == tuple(b*x for x in digits), "recovery")
    require(len(seen) == 19683 and overflow, "coverage")
    require(2*3**8 <= 2**15 < 2*3**9, "half-space capacity")


def assembly():
    include = Path(check_output(["go", "env", "GOROOT"], text=True).strip())/"pkg/include"
    listing = check_output(["go", "tool", "asm", "-p", "fmatrix/internal/tritcarry",
                            "-I", str(include), "-I", str(SRC), "-S", "-o", os.devnull,
                            str(SRC/"nine_wide_arm64.s")], text=True,
                           env=dict(os.environ, GOARCH="arm64"))
    raw = bytearray()
    for line in listing.splitlines():
        match = re.match(r"^\s*0x([0-9a-f]+) ((?:[0-9a-f]{2} ){4,16})", line)
        if match:
            require(len(raw) == int(match[1], 16), "listing gap")
            raw.extend(bytes.fromhex(match[2]))
    return [x for x, in iter_unpack("<I", raw)]


def linked():
    """Build but do not execute the test binary. Inspect only its leaf."""
    with TemporaryDirectory() as folder:
        binary = Path(folder)/"nine.test"
        env = dict(os.environ, GOARCH="arm64", CGO_ENABLED="0")
        check_output(["go", "test", "-p", "1", "-c", "-o", str(binary), "./internal/tritcarry"],
                     cwd=ROOT, env=env)
        listing = check_output(["go", "tool", "objdump", "-s",
                                r"tritcarry[.]nine18x4([.]abi0)?$", str(binary)], text=True)
    rows = [line.split() for line in listing.splitlines() if line.strip() and not line.startswith("TEXT")]
    require(rows and all(int(row[1], 16) == int(rows[0][1], 16)+4*j
                         for j, row in enumerate(rows)), "linked symbol")
    return [int(row[2], 16) for row in rows]


def check_body(words, constants):
    """Label each byte value with its K8 index and nine exact coefficients."""
    hit, counts, reg = Counter(), Counter(), {}
    left, right = 0, 0
    target = tuple(PROJECTION.values())
    for ins in words:
        d, x, y = ins & 31, (ins >> 5) & 31, (ins >> 16) & 31
        op = ins & 0xffe0fc00
        if ins == 0x4cdf2032:  # LD1 x4, R1 postincrement 64
            for j in range(4):
                reg[d+j] = ("a", left//2, target[4*(left % 2)])
                left += 1
            counts["a_load"] += 1
        elif ins == 0x4cdf20b6:  # LD1 x4, R5 postincrement 64
            for j in range(4):
                reg[d+j] = ("b", right//2, right % 2)
                right += 1
            counts["b_load"] += 1
        elif op == 0x4e80a400:  # SMMLA
            row, pair = divmod(d, 2)
            kind, depth, coeff = reg[x]
            require(kind == "a" and coeff == target[row], "projection or destination")
            require(reg[y] == ("b", depth, pair), "right operand")
            hit[depth, pair, row] += 1
            counts["mac"] += 1
        else:
            kind, depth, a = reg[x]
            require(kind == "a" and d in (18, 19, 20, 21, 31), "left temporaries")
            if op == 0x4e209c00:  # MUL .16B
                values = tuple(s8(v*constants[y]) for v in a)
                counts["vmul_byte"] += 1
            elif op == 0x4e209400:  # MLA .16B
                require(reg[d][:2] == ("a", depth), "mixed left depths")
                values = tuple(s8(u+v*constants[y]) for u, v in zip(reg[d][2], a))
                counts["vmla_byte"] += 1
            elif op == 0x4f005400 and y == 10:  # SHL .16B,#2
                values = tuple(s8(4*v) for v in a)
                counts["vshl_byte"] += 1
            else:
                raise AssertionError(f"unexpected depth instruction {ins:#x}")
            require(sum(map(abs, values)) <= 127, "nonlinear byte map")
            reg[d] = ("a", depth, values)
    require(left == right == 8 and hit == Counter(product(range(4), range(2), range(9))),
            "octet coverage")
    predicted = price(18, 128)
    for key in ("mac", "a_load", "b_load", "vmul_byte", "vmla_byte", "vshl_byte"):
        require(counts[key]*4 == predicted[key], "count "+key)


def check_inverse(words):
    """One coefficient for each column pair and trit, plus the bias.

    Multiplications and additions are modulo 2**32 until a shift. Prove
    the exact unwrapped form fits a signed lane just before each shift.
    """
    def fits(v):
        return sum(map(abs, v[:-1]))*128*KMAX+abs(v[-1]) < 2**31

    require(words[:4] == [0x4f000476, 0x4f000497, 0x4f0004b8, 0x4f3756d9],
            "inverse constants")
    reg = {}
    for j, (label, coeff) in enumerate(PROJECTION.items()):
        for pair in range(2):
            row = tuple(v if p == pair else 0 for p in range(2) for v in coeff)
            reg[2*j+pair] = row + (84*int(label == "W"),)
    floors = {}
    for ins in words[4:-9]:
        d, x, y = ins & 31, (ins >> 5) & 31, (ins >> 16) & 31
        op = ins & 0xffe0fc00
        require(d < 22 and (d not in floors or op == 0x4f201400), "inverse clobber")
        if op in (0x4ea09400, 0x6ea09400):  # MLA, MLS .4S
            factor = {22: 3, 23: 4, 24: 5}[y]*(1 if op == 0x4ea09400 else -1)
            reg[d] = tuple(a+b*factor for a, b in zip(reg[d], reg[x]))
        elif op == 0x6ea08400:  # SUB .4S
            reg[d] = tuple(a-b for a, b in zip(reg[x], reg[y]))
        elif op == 0x4ea0b400 and y == 25:  # SQDMULH with 3<<23
            require(fits(reg[x]), "signed input to high product")
            # Only MIN_INT*MIN_INT can saturate. Save this non-linear
            # term until the corresponding SSRA completes the division.
            floors[d] = tuple(3*v for v in reg[x])
            reg.pop(d, None)
        elif op == 0x4f201400 and y == 24:  # SSRA .4S,#8
            f, u = floors.pop(d), reg[x]
            require(fits(u) and all(v % 4 == 0 for v in u), "U is divisible by four")
            # 0 <= U mod 256 <= 252. For the two floors to cancel
            # exactly the total constant must lie in [252,255].
            summed = tuple(a+b for a, b in zip(f, u))
            require(252 <= summed[-1] < 256 and all(v % 256 == 0 for v in summed[:-1]),
                    "high product carry")
            reg[d] = tuple(v//256 for v in summed)
        elif op == 0x4f200400 and y in (24, 25):  # SSHR .4S,#8 or #7
            div = 1 << (32-y)
            v = reg[x]
            require(fits(v) and 0 <= v[-1] < div and all(a % div == 0 for a in v[:-1]),
                    "unsafe exact division")
            reg[d] = tuple(a//div for a in v)
        else:
            raise AssertionError(f"unexpected recovery instruction {ins:#x}")
    require(not floors, "unpaired high product")
    for row, ins in enumerate(words[-9:]):
        require(ins & ~31 == 0x4c9f8c00, "ST2 .2D, R0 postincrement 32")
        for pair in range(2):
            expected = tuple(int(j == pair*9+row) for j in range(19))
            require(reg[(ins & 31)+pair] == expected, "store order or wrong inverse")


def audit(words):
    end = words.index(0xd65f03c0)
    require(all(v == 0 for v in words[end+1:]), "unexpected words after RET")
    loops = []
    for pc, ins in enumerate(words[:end]):
        if ins & 0xff00001f == 0x54000001:
            offset = (ins >> 5) & 0x7ffff
            require(offset >= 1 << 18, "loop direction")
            loops.append((pc+offset-(1 << 19), pc))
    ((start, inner), (outer, finish)) = loops
    require(words[:5] == [0xf94007e0, 0xf9400be1, 0xf9400fe2, 0xf94013e3, 0xf94017e4],
            "ABI loads")
    constants = {}
    for ins in words[5:outer]:
        require(ins & 0xfff8fc00 == 0x4f00e400, "MOVI .16B")
        constants[ins & 31] = ((ins >> 11) & 224) | ((ins >> 5) & 31)
    require(constants == {26: 3, 27: 9, 28: 27, 29: 28, 30: 128}, "multipliers")
    require(words[outer:outer+2] == [0xaa0203e5, 0xd345fc86], "right reset and k/32")
    zero = [(0x4f020680 if j in (2, 3) else 0x4f00e400)+j for j in range(18)]
    require(words[outer+2:start] == zero, "accumulator initialization")
    require(words[inner-1] == 0xf10004c6 and words[finish-1] == 0xf1000463, "loop counters")
    require(outer+1 == 11 and end == finish+1 and inner+1-start == 106 and
            finish-outer-inner+start == 79, "instruction count")
    check_body(words[start:inner-1], constants)
    check_inverse(words[inner+1:finish-1])
    return end+1


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--asm", action="store_true", help="assemble and audit all words")
    parser.add_argument("--linked", action="store_true", help="also inspect a Go test executable")
    args = parser.parse_args()
    scalar_check()
    if args.asm or args.linked:
        code = assembly()
        length = audit(code)
        print(length, "instructions through RET")
        if args.linked:
            image = linked()
            require(audit(image) == length and code[:length] == image[:length], "link mismatch")
            print("linked AArch64 instructions match")
    from trit_span import price as span
    from trit_radix28w import price as radix
    print("m k nine lookup28 span span_pair")
    for k in (128, 256, 512, 1024, 4096, KMAX):
        m = 720
        p, q, r = price(m, k), radix(m, k, 4, True), span(m, k)
        require(p["mac"] == q["mac"] == r["smmla"], "common matrix size")
        print(m, k, p["with_right"], q["total"]+p["right"], r["total"], r["pair"])


if __name__ == "__main__":
    main()
