"""Audit the four readers of untransposed right columns. No timing."""
import os
import re
import subprocess
from collections import Counter
from itertools import product
from pathlib import Path
from struct import iter_unpack, pack

from trit_carry_one import ints, lanes, signed

ROOT = Path(__file__).resolve().parents[1]
WEIGHTS = (1, -3, 9, 28, 84)
TRITS = list(product((-1, 0, 1), repeat=5))


def price(m, k, n, rows, table=True):
    """One bulk call. Left storage includes a non-overlapped two-bit tail."""
    if (m < 1 or not 128 <= k <= 65408 or k % 128 or
            n not in (1, 2) or rows not in (10, 30)):
        raise ValueError("shape")
    g, r = divmod(m, 10)
    u = g//3 if rows == 30 else 0
    v, t = g-3*u, k//32
    fixed = (13 if table else 11) if g else 0
    if n == 1:
        total = fixed+u*(66+126*t)+v*(31+44*t)
    else:
        total = fixed+u*(69+131*t)+v*(26+49*t)
    steps = g*(k//8)
    if not table:
        total += 2*steps
    return dict(total=total, fixed=fixed, left=2*g*k+r*(k//4), table=0,
                lookup=64 if table and g else 0, a_read=2*g*k, b_read=n*k*(u+v),
                write=40*n*g, passes=u+v, mac=5*steps, vmul=2*steps,
                vmla_byte=steps, tbl=steps if table else 0,
                shifts=steps if table else 4*steps, main30=u, main10=v,
                recoveries=2*u+v if n == 1 else g)


def encode(row):
    return sum(d*w for d, w in zip(row, WEIGHTS))


def lookup_table():
    # Derive the table from the five original trits, not from Go.
    lookup = {64: 0}
    for row in TRITS:
        i = ((encode(row) & 255)+2) >> 2
        val = 16*(row[3]+3*row[4])
        assert lookup.setdefault(i, val) == val
    assert set(lookup) == set(range(65))-{32}
    return bytes(lookup.get(i, 0) & 255 for i in range(64))


def check_scalar():
    table = lookup_table()
    assert len(set(map(encode, TRITS))) == 243
    for row in TRITS:
        p = encode(row)
        i = ((p & 255)+2) >> 2
        t = signed(table[i]) if i < 64 else 0
        h = (p+2) >> 2
        assert t == ((h+(h >> 3)+4) >> 3) << 4 == 16*(row[3]+3*row[4])
        a, c = signed(-3*p), signed(t-28*p)
        b = signed(-3*c)
        # Projected columns are linear over the full cube.
        r, s, u, v, w = row
        assert a == -3*r+9*s-27*u-84*v+4*w
        assert c == -28*r+84*s+4*u
        assert b == 84*r+4*s-12*u
        for right in range(-128, 128):
            scale = 65408*right
            z = (4*p-7*t)*scale
            e = signed((a+3*p)*scale, 32) >> 8
            assert (signed(z+3*b*scale, 32) >> 8, signed((b+3*c)*scale, 32) >> 8,
                    signed(c*scale+7*z, 32) >> 8, (t*scale >> 4)-3*e, e) == tuple(
                        d*scale for d in row)


def fixture(m, k, n):
    """The dense oracle uses neither a lookup nor a decoded coefficient."""
    b = bytes((41*j+67*h+j*h+3*(j//5)-128) & 255 for j in range(k) for h in range(n))
    z = bytearray()
    dst = [0]*(m*n)
    for i in range(0, m, 10):
        for start in range(0, k, 8):
            for lane in range(2):
                for j in range(start, start+8):
                    row = TRITS[(19*i+2*j+lane) % 243]
                    z.append(encode(row) & 255)
                    for r, value in enumerate(row):
                        for h in range(n):
                            dst[(i+2*r+lane)*n+h] += value*signed(b[j*n+h])
    return z, b, pack(f"<{m*n}i", *dst)


def assemble():
    env = dict(os.environ, GOARCH="arm64")
    include = subprocess.check_output(["go", "env", "GOROOT"], text=True, env=env).strip()+"/pkg/include"
    path = ROOT/"internal/tritcarry/radix28s_arm64.s"
    listing = subprocess.check_output(["go", "tool", "asm", "-I", include, "-S",
                                       "-o", os.devnull, str(path)], text=True, env=env)
    files = {}
    for line in listing.splitlines():
        if " STEXT " in line:
            symbol = line.split()[0].split(".")[-1]
            files[symbol] = bytearray()
        if hit := re.match(r"\s+0x(\w+) ((?:[0-9a-f]{2} ){1,16}) ", line):
            assert len(files[symbol]) == int(hit[1], 16)
            files[symbol].extend(bytes.fromhex(hit[2]))
    return {key: [w for w, in iter_unpack("<I", raw)] for key, raw in files.items()}


def run(code, m, k, n, rows, table):
    """Trace A64 words including both store lanes and every active load."""
    z, b, expected = fixture(m, k, n)
    dst, lookup = bytearray(), lookup_table()
    u, v = divmod(m//10, 3) if rows == 30 else (0, m//10)
    stack = [0, 0, 0, u, v, k] + ([0] if table else [])
    reg, vec = [None]*32, [None]*32
    pc = flags = 0
    seen, used, indices = set(), set(), set()
    c = Counter()
    while True:
        assert 0 <= pc < len(code) and c["total"] < 100000
        seen.add(pc)
        w = code[pc]
        d, x, y = w & 31, (w >> 5) & 31, (w >> 16) & 31
        op = w & 0xffe0fc00
        to = pc+1
        c["total"] += 1
        if w == 0xd65f03c0:
            break
        if w >> 22 == 0xf9400000 >> 22:
            arg = ((w >> 10) & 4095)-1
            assert x == 31 and 0 <= arg < len(stack)
            reg[d] = stack[arg]
        elif w >> 24 == 0xb4:
            if not reg[d]:
                to = pc+signed(w >> 5, 19)
        elif w >> 24 == 0xf1:
            flags = reg[x]-((w >> 10) & 4095)
            reg[d] = flags
        elif w >> 24 == 0x54:
            assert w & 15 == 1
            if flags:
                to = pc+signed(w >> 5, 19)
        elif w >> 24 == 0x8b:
            reg[d] = reg[x]+(reg[y] << ((w >> 10) & 63))
        elif op == 0xaa000000 and x == 31:
            reg[d] = reg[y]
            if d == 6:
                c["passes"] += 1
        elif w & 0xfff8fc00 == 0x4f00e400:
            vec[d] = bytes([32*(y & 7)+x])*16
        elif op == 0x4f000400:
            vec[d] = lanes([32*(y & 7)+x]*4)
        elif op == 0x4c402000:
            assert table and x == 10 and reg[x] == 0
            for j in range(4):
                vec[d+j] = lookup[16*j:16*j+16]
            c["lookup"] += 64
        elif op in (0x4de0ec00, 0x4cc08000):  # LD4R, LD2
            j = reg[x]
            assert x == 6 and y == 31 and 0 <= j <= len(b)-32
            if op == 0x4de0ec00:
                for h in range(4):
                    vec[d+h] = b[j+8*h:j+8*h+8]*2
            else:
                vec[d] = b[j:j+32:2]
                vec[d+1] = b[j+1:j+32:2]
            reg[x] += 32
            c["b_read"] += 32
        elif op in (0x4ec03800, 0x4ec07800):
            j = 0 if op == 0x4ec03800 else 8
            vec[d] = vec[x][j:j+8]+vec[y][j:j+8]
        elif op == 0x4cc02000:
            j = reg[x]
            assert x in (1, 8, 9) and y == 31 and j % 64 == 0
            assert 0 <= j <= len(z)-64 and j not in used
            used.add(j)
            for h in range(4):
                vec[d+h] = z[j+h*16:j+h*16+16]
            reg[x] += 64
            c["a_read"] += 64
        elif op == 0x4e006000:  # TBL4
            words = b"".join(vec[x:x+4])
            indices.update(vec[y])
            vec[d] = bytes(words[i] if i < 64 else 0 for i in vec[y])
            c["tbl"] += 1
        elif op in (0x4f002400, 0x6f002400):  # SRSHR, URSHR
            shift = 16-y
            assert 1 <= shift <= 8
            values = vec[x] if op == 0x6f002400 else map(signed, vec[x])
            vec[d] = bytes(((a+(1 << (shift-1))) >> shift) & 255 for a in values)
            c["shifts"] += 1
        elif op == 0x4f001400:  # SSRA
            assert y == 13
            vec[d] = bytes((a+(signed(v) >> 3)) & 255 for a, v in zip(vec[d], vec[x]))
            c["shifts"] += 1
        elif op == 0x4f005400:
            assert y == 12
            vec[d] = bytes((a << 4) & 255 for a in vec[x])
            c["shifts"] += 1
        elif op == 0x4e209c00:
            vec[d] = bytes((a*v) & 255 for a, v in zip(vec[x], vec[y]))
            c["vmul"] += 1
        elif op == 0x4e209400:
            vec[d] = bytes((a+v*q) & 255 for a, v, q in zip(vec[d], vec[x], vec[y]))
            c["vmla_byte"] += 1
        elif op in (0x4e809400, 0x4e80a400):  # SDOT, SMMLA
            acc = list(ints(vec[d]))
            for i in range(4):
                if op == 0x4e809400:
                    j = h = i*4
                    size = 4
                else:
                    j, h, size = (i//2)*8, (i%2)*8, 8
                acc[i] += sum(signed(vec[x][j+r])*signed(vec[y][h+r]) for r in range(size))
            vec[d] = lanes(acc)
            c["mac"] += 1
        elif op == 0x4ea0bc00:
            values = ints(vec[x])+ints(vec[y])
            vec[d] = lanes(values[i]+values[i+1] for i in (0, 2, 4, 6))
        elif op == 0x4ea01c00:
            assert x == y
            vec[d] = vec[x]
            c["recoveries"] += 1
        elif op == 0x4f205400:
            assert y == 2
            vec[d] = lanes(v << 2 for v in ints(vec[x]))
        elif op in (0x4ea09400, 0x6ea09400):
            sign = 1 if op == 0x4ea09400 else -1
            vec[d] = lanes(a+sign*v*q for a, v, q in zip(ints(vec[d]), ints(vec[x]), ints(vec[y])))
        elif op == 0x4f200400:
            shift = 32-y
            assert shift in (4, 8) and all(v % (1 << shift) == 0 for v in ints(vec[x]))
            vec[d] = lanes(v >> shift for v in ints(vec[x]))
        elif op in (0x0da0a400, 0x4da0a400, 0x0d808400, 0x4d808400):  # ST4/ST1
            assert x == 0 and y == 31
            j = 8*((w >> 30) & 1)
            for r in range(4 if w & 0x200000 else 1):
                dst.extend(vec[d+r][j:j+8])
        elif op in (0x4c802800, 0x4c807800):
            assert x == 0 and y == 31
            for r in range(4 if op == 0x4c802800 else 1):
                dst.extend(vec[d+r])
        else:
            raise AssertionError((pc, hex(w)))
        pc = to
    c["write"] = len(dst)
    assert dst == expected and len(used)*64 == len(z) and reg[6] == len(b)
    assert indices == (set(range(65))-{32} if table else set())
    p = price(m, k, n, rows, table)
    fields = ("total", "passes", "mac", "vmul", "vmla_byte", "tbl", "shifts",
              "a_read", "b_read", "lookup", "write", "recoveries")
    assert c == Counter({key: p[key] for key in fields}), (c, p)
    return seen


def check():
    check_scalar()
    asm = assemble()
    assert len(asm) == 4
    for table, prefix in ((True, "lookup28"), (False, "shift28")):
        for n, suffix in enumerate(("Dot", "MM"), 1):
            code = asm[prefix+suffix]
            seen = set()
            for m, k in ((10, 128), (30, 256), (50, 384), (70, 128), (80, 256)):
                for rows in (10, 30):
                    seen |= run(code, m, k, n, rows, table)
            assert seen == {i for i, word in enumerate(code) if word}
            print(prefix+suffix, len(seen), "instruction positions")
    print("m k n lookup10 lookup30 shift10 shift30 right10_B right30_B")
    for m, k in ((20, 128), (30, 128), (80, 128), (120, 1024), (180, 128)):
        for n in (1, 2):
            entries = [price(m, k, n, rows, table) for table in (True, False) for rows in (10, 30)]
            assert len({entry["mac"] for entry in entries}) == 1
            print(m, k, n, *(entry["total"] for entry in entries),
                  *(entry["b_read"] for entry in entries[:2]))


if __name__ == "__main__":
    check()
