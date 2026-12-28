"""Native A64 stream28H kernels. Inspect instructions and values without timing."""
from collections import Counter
from itertools import product
import os
from pathlib import Path
import re
from struct import iter_unpack, pack
import subprocess

from trit_carry_one import ints, lanes, signed


def price(m, k, n, table=True):
    """Main asm call only. left includes any unprocessed non-overlap tail."""
    if m < 1 or k % 128 or not 128 <= k <= 65408 or n not in (1, 2):
        raise ValueError("shape")
    g, r = divmod(m, 10)
    a, h = divmod(g, 4)
    fixed = (10 + 2*table + (a > 0)) if g else 0
    step = k//(16 if table else 32)
    if n == 1:
        full, short = (87, 24) if table else (199, 52)
        total = fixed + a*(75+step*full) + h*(31+step*short)
        recoveries = 2*a+h
    else:
        full, short = (89, 26) if table else (204, 57)
        total = fixed + a*(91+step*full) + h*(26+step*short)
        recoveries = g
    vectors = g*(k//8)
    lookup = 64 if table and g else 0
    return dict(total=total, core=total, fixed=fixed, left=g*2*k+r*(k//4),
                a_read=2*g*k, b_read=(a+h)*n*k, passes=a+h, write=40*n*g,
                table=0, lookup=lookup, lut_read=lookup, mac=5*vectors, vmul=2*vectors,
                shifts=vectors*(1 if table else 4),
                vmls_byte=vectors, tbl=vectors*table, ssra=vectors*(not table),
                recoveries=recoveries, main40=a, main10=h)


LUT = bytes((16*((i+3)//7) if i < 32 else 0 if i == 32 else
             -16*((67-i)//7)) & 255 for i in range(64))


def check_word():
    """Every valid byte, endpoint signs and maximum inner length."""
    words = set()
    used = set()
    for row in product((-1, 0, 1), repeat=5):
        a, b, c, d, e = row
        p = a-3*b+9*c+28*d+84*e
        index = ((p & 255)+2) >> 2
        h = (p+2) >> 2
        t1 = signed(LUT[index]) if index < 64 else 0
        t2 = ((h+(h >> 3)+4) >> 3) << 4
        assert t1 == t2 == 16*(d+3*e)
        cc = signed(t1-28*p)
        pp = p, signed(-3*cc), cc, t1, signed(-3*p)
        for coef in (1, 65408 * -128, 65408 * 127):
            vp, vb, vc, vt, va = (x*coef for x in pp)
            z = signed(4*vp-7*vt, 32)
            ve = signed(va+3*vp, 32) >> 8
            out = (signed(z+3*vb, 32) >> 8, signed(vb+3*vc, 32) >> 8,
                   signed(vc+7*z, 32) >> 8, (vt >> 4)-3*ve, ve)
            assert out == tuple(coef*v for v in row)
        words.add(p)
        used.add(index)
    assert len(words) == 243 and used == set(range(65))-{32}


def fixture(m, k, n):
    b = bytes((111*t+53*t*j+71*j+t//7-128) & 255 for t in range(k) for j in range(n))
    z, out = bytearray(), [0]*(m*n)
    for i in range(0, m, 10):
        for start in range(0, k, 8):
            for r in range(2):
                for t in range(start, start+8):
                    pattern = (19*i+2*t+r) % 243
                    p = 0
                    for j, w in enumerate((1, -3, 9, 28, 84)):
                        v = pattern % 3 - 1
                        pattern //= 3
                        p += w*v
                        for s in range(n):
                            out[(i+r+2*j)*n+s] += v*signed(b[t*n+s])
                    z.append(p & 255)
    return z, b, pack(f"<{m*n}i", *out)


def assemble():
    path = Path(__file__).resolve().parents[1]/"internal"/"tritcarry"/"radix28h_arm64.s"
    inc = subprocess.check_output(["go", "env", "GOROOT"], text=True).strip()+"/pkg/include"
    listing = subprocess.check_output(["go", "tool", "asm", "-S", "-I", inc,
                                       "-o", os.devnull, str(path)],
                                      env=dict(os.environ, GOARCH="arm64"), text=True)
    out = {}
    for line in listing.splitlines():
        if " STEXT " in line:
            name = line.split()[0].split(".")[-1]
            out[name] = bytearray()
        if hit := re.match(r"\s+0x(\w+) ((?:[0-9a-f]{2} ){1,16}) ", line):
            assert len(out[name]) == int(hit[1], 16)
            out[name].extend(bytes.fromhex(hit[2]))
    return {name: [w for w, in iter_unpack("<I", data)] for name, data in out.items()}


def run(code, m, k, n, table):
    """Follow branches, lane widths, postincrements and modular arithmetic."""
    z, b, want = fixture(m, k, n)
    dst = bytearray()
    reg = [0]*32
    vec = [bytes([0xd1])*16 for _ in range(32)]
    pc = flags = 0
    c = Counter()
    seen, used = set(), set()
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
        if w >> 24 == 0xf9:
            slot = (w >> 10) & 4095
            assert x == 31 and d == (0, 1, 2, 3, 4, 7)[slot-1]
            reg[d] = (0, 0, 0, m, k, 0)[slot-1]
        elif w >> 24 in (0xd1, 0xf1):
            value = reg[x]-((w >> 10) & 4095)
            if d != 31:
                reg[d] = value
            if w >> 24 == 0xf1:
                flags = value
        elif w >> 24 == 0x54:
            if {1: flags != 0, 2: flags >= 0, 3: flags < 0}[w & 15]:
                to = pc+signed(w >> 5, 19)
        elif w >> 24 == 0xb4:
            if not reg[d]:
                to = pc+signed(w >> 5, 19)
        elif op == 0xaa000000 and x == 31:
            reg[d] = reg[y]
            if d == 5:
                c["passes"] += 1
        elif w >> 24 == 0x8b:
            reg[d] = reg[x]+(reg[y] << ((w >> 10) & 63))
        elif op == 0x4f00e400:
            vec[d] = bytes([32*(y & 7)+x])*16
        elif op == 0x4f000400:
            vec[d] = lanes([32*(y & 7)+x]*4)
        elif op == 0x4c402000:
            assert x == 7 and table
            for j in range(4):
                vec[d+j] = LUT[16*j:16*j+16]
            c["lut_read"] += 64
        elif op in (0x4de0cc00, 0x4de0ec00, 0x4cc08000):
            pos = reg[x]
            size = 16 if op == 0x4de0cc00 else 32
            assert x == 5 and 0 <= pos <= len(b)-size and y == 31
            if op == 0x4cc08000:
                vec[d], vec[d+1] = b[pos:pos+32:2], b[pos+1:pos+32:2]
            else:
                for j in range(size//8):
                    vec[d+j] = b[pos+8*j:pos+8*j+8]*2
            c["b_read"] += size
            reg[x] += size
        elif op in (0x4ec03800, 0x4ec07800):
            lo = 0 if op == 0x4ec03800 else 8
            vec[d] = vec[x][lo:lo+8]+vec[y][lo:lo+8]
        elif op in (0x4cc02000, 0xacc05400):
            size = 64 if op == 0x4cc02000 else 32
            assert y == (31 if size == 64 else 1)
            pos = reg[x]
            assert 0 <= pos <= len(z)-size and pos % size == 0
            for j in range(size//16):
                off = pos+16*j
                assert off not in used
                used.add(off)
                vec[d+j] = z[off:off+16]
            c["a_read"] += size
            reg[x] += size
        elif op in (0x6f002400, 0x4f002400):
            count = 16-y
            values = vec[x] if op == 0x6f002400 else map(signed, vec[x])
            vec[d] = bytes(((u+(1 << (count-1))) >> count) & 255 for u in values)
        elif op == 0x4e006000:
            lut = b"".join(vec[x:x+4])
            vec[d] = bytes(lut[u] if u < 64 else 0 for u in vec[y])
            c["tbl"] += 1
        elif op == 0x4f001400:
            vec[d] = bytes((a+(signed(u) >> (16-y))) & 255 for a, u in zip(vec[d], vec[x]))
            c["ssra"] += 1
        elif op == 0x4f005400:
            vec[d] = bytes((u << (y-8)) & 255 for u in vec[x])
        elif op == 0x4e209c00:
            vec[d] = bytes((u*v) & 255 for u, v in zip(vec[x], vec[y]))
            c["vmul"] += 1
        elif op == 0x6e209400:
            vec[d] = bytes((a-u*v) & 255 for a, u, v in zip(vec[d], vec[x], vec[y]))
            c["vmls_byte"] += 1
        elif op in (0x4e809400, 0x4e80a400):
            sums = list(ints(vec[d]))
            for j in range(4):
                ix, iy, width = ((4*j, 4*j, 4) if op == 0x4e809400
                                 else (8*(j//2), 8*(j % 2), 8))
                sums[j] += sum(signed(vec[x][ix+t])*signed(vec[y][iy+t])
                               for t in range(width))
            vec[d] = lanes(sums)
            c["mac"] += 1
        elif op == 0x4ea0bc00:
            values = ints(vec[x])+ints(vec[y])
            vec[d] = lanes(values[j]+values[j+1] for j in range(0, 8, 2))
        elif op == 0x4ea01c00:
            assert x == y
            vec[d] = vec[x]
        elif op == 0x4f205400:
            vec[d] = lanes(u << y for u in ints(vec[x]))
        elif op in (0x4ea09400, 0x6ea09400):
            direction = 1 if op == 0x4ea09400 else -1
            vec[d] = lanes(a+direction*u*v for a, u, v in
                           zip(ints(vec[d]), ints(vec[x]), ints(vec[y])))
        elif op == 0x4f200400:
            count = 32-y
            assert count in (4, 8) and all(u % (1 << count) == 0 for u in ints(vec[x]))
            vec[d] = lanes(v >> count for v in ints(vec[x]))
        elif op in (0x0da0a400, 0x4da0a400, 0x0d808400, 0x4d808400,
                    0x4c802800, 0x4c807800):
            assert x == 0 and reg[x] == len(dst) and y == 31
            many = op in (0x0da0a400, 0x4da0a400, 0x4c802800)
            size = 8 if n == 1 else 16
            off = 8 if n == 1 and w >> 30 & 1 else 0
            for j in range(4 if many else 1):
                dst.extend(vec[d+j][off:off+size])
            c["write"] += len(dst)-reg[x]
            reg[x] = len(dst)
        else:
            raise AssertionError((pc, hex(w)))
        pc = to
    assert dst == want and len(used)*16 == len(z) and reg[5] == len(b)
    ref = price(m, k, n, table)
    keys = ("total", "a_read", "b_read", "passes", "write", "mac", "vmul",
            "vmls_byte", "tbl", "ssra", "lut_read")
    assert c == Counter({key: ref[key] for key in keys}), (m, k, n, table, c, ref)
    return seen


def check():
    check_word()
    obj = assemble()
    for table in (True, False):
        for n, suffix in ((1, "One"), (2, "Two")):
            name = ("lookup28" if table else "shift28")+suffix
            code = obj[name]
            seen = set()
            for m, k in ((10, 128), (30, 256), (40, 128), (50, 128), (60, 128),
                         (70, 128), (80, 256), (100, 384)):
                seen |= run(code, m, k, n, table)
            assert seen == {i for i, w in enumerate(code) if w}
            print(name, len(seen), "instruction positions")
    print("m k lookup1 shift1 lookup2 shift2 passes (body only)")
    for m, k in ((10, 128), (30, 128), (40, 128), (70, 128), (80, 128),
                 (239, 128), (240, 128), (241, 128), (240, 8192), (240, 65408)):
        print(m, k, *(price(m, k, n, table)["total"] for n in (1, 2)
                      for table in (True, False)), price(m, k, 1, True)["passes"])


if __name__ == "__main__":
    check()
