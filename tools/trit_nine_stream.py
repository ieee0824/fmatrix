"""A64 instruction and numerical checks for nine trits in two bytes."""
import os
import re
import subprocess
from collections import Counter
from itertools import product
from pathlib import Path
from struct import iter_unpack, pack

from trit_carry_one import ints, lanes, signed

ROOT = Path(__file__).resolve().parents[1]


def price(m, k, n, rows):
    """One call on complete 18-row groups. Left includes the two-bit tail."""
    if (m < 1 or not 128 <= k <= 65408 or k % 128 or
            n not in (1, 2) or rows not in (18, 36)):
        raise ValueError("shape")
    g, rem = divmod(m, 18)
    u = g//2 if rows == 36 else 0
    v, t = g-2*u, k//32
    fixed = 14 if g else 0
    if n == 1:
        total = fixed+u*(65+135*t)+v*(51+69*t)
    else:
        total = fixed+u*(78+140*t)+v*(42+74*t)
    steps = 4*g*t
    return dict(total=total, fixed=fixed, left=4*g*k+rem*(k//4), table=0,
                a_read=4*g*k, b_read=(u+v)*n*k, write=72*g*n, passes=u+v,
                mac=9*steps, vmul=5*steps, vmla_byte=steps, shl_byte=steps,
                recoveries=u+v if n == 1 else g, main36=u, main18=v)


def encode(row):
    a, b, c, d, e, f, g, h, t = row
    return a-3*b-9*c-64*d+18*t, 2*e-10*f-28*g-86*h+t


def check_scalar():
    alphabet, residues = set(), set()
    for row in product((-1, 0, 1), repeat=9):
        p, q = encode(row)
        assert -128 <= min(p, q) and max(p, q) <= 127
        alphabet.add((p, q))
        u, v, w = (signed(c*p) for c in (4, 28, 84))
        r, s, h = (signed(c*q) for c in (3, 9, 27))
        i = signed(u+128*q)
        d = u-i
        assert d == 128*row[8]
        exact = (3*w+u, w-3*v, v-3*u-4*i, u-4*p, r-q-s+5*h-d,
                 h-3*s, s-3*r, r-3*q, 2*d)
        assert exact == tuple(256*x for x in row)
        # Include 32 to hit U mod 256 = 128, absent from the input codes
        # alone and from the extreme right columns below.
        for scale in (1, 32, -128, 127, -128*65408, 127*65408):
            biased = scale*w+84
            residues.add((scale*u) % 256)
            assert (3*biased)//256+(scale*u)//256 == scale*row[0]
            assert signed(biased-3*scale*v, 32) >> 8 == scale*row[1]
    assert len(alphabet) == 19683 and residues == set(range(0, 256, 4))
    # a=-1 with all other trits zero and right=1 gives U=-4, W=-84.
    # An initial W of 83 is too small for a residue of 252.
    assert (3*(-84+83))//256+(-4)//256 == -2
    assert (3*(-84+84))//256+(-4)//256 == -1


def fixture(m, k, n):
    """Generate the dense result directly, before forming the two bytes."""
    b = bytes((41*j+67*h+j*h+3*(j//5)-128) & 255 for j in range(k) for h in range(n))
    z = bytearray()
    dst = [0]*(m*n)
    for i in range(0, m, 18):
        for start in range(0, k, 8):
            packed = []
            for lane in range(2):
                for j in range(start, start+8):
                    pattern = ((i//9+lane)*k+j)*1783 % 19683
                    row = tuple(pattern//3**r % 3-1 for r in range(9))
                    for r, value in enumerate(row):
                        for h in range(n):
                            dst[(i+2*r+lane)*n+h] += value*signed(b[j*n+h])
                    packed.append(encode(row))
            for part in zip(*packed):
                z.extend(x & 255 for x in part)
    return z, b, pack(f"<{m*n}i", *dst)


def assemble():
    env = dict(os.environ, GOARCH="arm64")
    include = subprocess.check_output(["go", "env", "GOROOT"], text=True, env=env).strip()+"/pkg/include"
    path = ROOT/"internal/tritcarry/nine_stream_arm64.s"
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


def run(code, m, k, n, rows):
    """Trace A64 words including both store lanes and every active load."""
    z, b, expected = fixture(m, k, n)
    dst = bytearray()
    u, v = divmod(m//18, 2) if rows == 36 else (0, m//18)
    stack = [0, 0, 0, u, v, k]
    reg, vec = [None]*32, [None]*32
    pc = flags = 0
    seen, used = set(), set()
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
            assert x == 31 and 0 <= arg < len(stack) and d == arg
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
            assert x in (1, 8) and y == 31 and j % 64 == 0
            assert 0 <= j <= len(z)-64 and j not in used
            used.add(j)
            for h in range(4):
                vec[d+h] = z[j+h*16:j+h*16+16]
            reg[x] += 64
            c["a_read"] += 64
        elif op == 0x4f005400:
            assert y == 10
            vec[d] = bytes((a << 2) & 255 for a in vec[x])
            c["shl_byte"] += 1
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
        elif op == 0x4f205400:
            assert y == 23
            vec[d] = lanes(v << 23 for v in ints(vec[x]))
        elif op == 0x4ea0b400:  # SQDMULH, signed high half of 2*a*b
            assert ints(vec[y]) == (3 << 23,)*4
            high = [(a*v) >> 31 for a, v in zip(ints(vec[x]), ints(vec[y]))]
            assert all(-(1 << 31) <= v < (1 << 31) for v in high)
            vec[d] = lanes(high)
            c["recoveries"] += 1
        elif op == 0x4f201400:  # SSRA #8
            assert y == 24 and all(a % 4 == 0 for a in ints(vec[x]))
            vec[d] = lanes(a+(v >> 8) for a, v in zip(ints(vec[d]), ints(vec[x])))
        elif op == 0x6ea08400:
            vec[d] = lanes(a-v for a, v in zip(ints(vec[x]), ints(vec[y])))
        elif op in (0x4ea09400, 0x6ea09400):
            sign = 1 if op == 0x4ea09400 else -1
            vec[d] = lanes(a+sign*v*q for a, v, q in zip(ints(vec[d]), ints(vec[x]), ints(vec[y])))
        elif op == 0x4f200400:
            shift = 32-y
            assert shift in (7, 8)
            rem = 84 if d == 19 else 0
            assert all(v % (1 << shift) == rem for v in ints(vec[x]))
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
    p = price(m, k, n, rows)
    fields = ("total", "passes", "mac", "vmul", "vmla_byte", "shl_byte",
              "a_read", "b_read", "write", "recoveries")
    assert c == Counter({key: p[key] for key in fields}), (c, p)
    return seen


def check():
    check_scalar()
    asm = assemble()
    assert set(asm) == {"streamNineDot", "streamNineMM"}
    for n, name in enumerate(("streamNineDot", "streamNineMM"), 1):
        code = asm[name]
        seen = set()
        for m, k in ((18, 128), (36, 256), (54, 3328), (72, 128), (90, 384)):
            for rows in (18, 36):
                seen |= run(code, m, k, n, rows)
        assert seen == {i for i, word in enumerate(code) if word}
        print(name, len(seen), "instruction positions")
    print("m k n rows18 rows36 right18_B right36_B")
    for m, k in ((18, 128), (36, 128), (54, 128), (90, 128), (720, 128), (720, 1024)):
        for n in (1, 2):
            a, b = (price(m, k, n, rows) for rows in (18, 36))
            assert a["mac"] == b["mac"] and a["a_read"] == b["a_read"]
            print(m, k, n, a["total"], b["total"], a["b_read"], b["b_read"])


if __name__ == "__main__":
    check()
