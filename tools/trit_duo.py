"""R23. Dual-width left layouts, integer checks and A64 path counts."""
import os
import re
import subprocess
from collections import Counter
from hashlib import sha256
from itertools import product
from pathlib import Path
from struct import iter_unpack, pack

from trit_lane import row_price, signed
from trit_vector import price as tail_pack
from trit_vector_one import price as tail_mul

ROOT = Path(__file__).resolve().parents[1]


def price(m, n=1, balanced=False):
    """Counts inside assembly entry points. The last <8 rows use R21."""
    if not 1 <= m <= 4096 or n not in (1, 2):
        raise ValueError("shape")
    q, r = divmod(m, 16)
    h, r = divmod(r, 8)
    main = int(q+h > 0)
    prep, cost, right = 0, 0, 0
    if main:
        if balanced:
            prep = 24+518*q+273*h
            cost = (14+255*q+134*h if n == 1 else 34+252*q+132*h)
        else:
            prep = 21+614*q+321*h
            cost = (47+264*q+141*h if n == 1 else 66+267*q+140*h)
        # Charge loads, zips and forming the actual bias here. Constants
        # independent of B such as the three masks stay in the scan.
        right = (4 if n == 1 else 24) + (0 if balanced else 31+(n == 1))
    mac = 8*(m-r)+16*main*(not balanced)
    if r:
        tail = tail_mul(r, n)
        prep += tail_pack(r)["prep"]
        cost += tail["total"]
        right += tail["right"]
        mac += tail["mac"]
    return dict(left=32*m, table=0, extra=0, prep=prep, right=right, scan=cost-right,
                total=cost, mac=mac, a_read=32*m, b_read=128*n*(main+bool(r)),
                write=4*m*n)


def byte(xs, balanced):
    a, b, c, d = xs
    return ((64*a+16*b+4*c+d) if balanced else (a+4*b+16*c+64*d+21)) & 255


def rows_at(i, g, r, balanced):
    if balanced:
        return tuple(i+8*(r//2)+r%2+2*j for j in range(4))
    return tuple(i+r+g*j for j in range(4))


def encode(rows, balanced):
    """Core only. The 1..7-row ending uses the existing R21 layout."""
    if not 8 <= len(rows) <= 4096 or len(rows) % 8 or any(
            len(row) != 128 or set(row)-{-1, 0, 1} for row in rows):
        raise ValueError("core shape or trit")
    out = bytearray()
    for i in range(0, len(rows), 16):
        g = min(4, (len(rows)-i)//4)
        for k in range(0, 128, 8):
            for r in range(g):
                idx = rows_at(i, g, r, balanced)
                for j in range(k, k+8):
                    out.append(byte([rows[z][j] for z in idx], balanced))
    return bytes(out)


def recover(code, b, balanced):
    """Run the four dot products, with biases before the final reduction."""
    if balanced:
        q = [sum(((signed(p)+(1 << (s-1))) >> s)*v for p, v in zip(code, b))
             for s in (6, 4, 2)]
        q.append(sum(signed(p)*v for p, v in zip(code, b)))
        return (q[0], *(q[i]-4*q[i-1] for i in range(1, 4)))
    s = sum(b)
    z = sum(signed(p)*v for p, v in zip(code, b))-21*s
    x, y, w = [sum(signed(p & mask)*v for p, v in zip(code, b))-bias*s
               for mask, bias in ((12, 4), (48, 16), (192, 0))]
    assert x % 4 == y % 16 == w % 64 == 0
    return z-x-y-w, x >> 2, y >> 4, w >> 6


def multiply(rows, packed, b, balanced):
    n = len(b)//128
    dst = [None]*(len(rows)*n)
    for i in range(0, len(rows), 16):
        g = min(4, (len(rows)-i)//4)
        for r in range(g):
            offs = range(32*i+8*r, 32*i+128*g, 8*g)
            code = b"".join(packed[j:j+8] for j in offs)
            assert len(code) == 128
            for j in range(n):
                values = recover(code, b[j::n], balanced)
                for z, x in zip(rows_at(i, g, r, balanced), values):
                    assert dst[n*z+j] is None
                    dst[n*z+j] = x
    assert dst == [sum(x*y for x, y in zip(row, b[j::n]))
                   for row in rows for j in range(n)]
    return pack(f"<{len(dst)}i", *dst)


def digest():
    h = sha256()
    for m in (8, 16, 24, 32):
        seed = 0x76715f3
        rows = []
        for i in range(m):
            row = []
            for j in range(128):
                seed = (seed*1664525+1013904223) & 0xffffffff
                row.append((seed >> 8) % 3-1)
            rows.append(row)
        b = [signed(33*j-128) for j in range(256)]
        for balanced in (False, True):
            data = encode(rows, balanced)
            h.update(data)
            for n in (1, 2):
                h.update(multiply(rows, data, b[:128*n], balanced))
    return h.hexdigest()


def assemble():
    """Read assembled words and count branch paths independently of Go tests."""
    root = subprocess.check_output(["go", "env", "GOROOT"], text=True).strip()
    out = {}
    for stem in ("duo", "balanced"):
        src = ROOT/"internal"/"tritduo"/(stem+"_arm64.s")
        text = subprocess.check_output(["go", "tool", "asm", "-S", "-o", os.devnull,
                                        "-I", root+"/pkg/include", str(src)],
                                       env=dict(os.environ, GOARCH="arm64"), text=True)
        for line in text.splitlines():
            if " STEXT " in line:
                name = line.split()[0].split(".")[-1]
                out[name] = bytearray()
            if hit := re.match(r"\s+0x(\w+) ((?:[0-9a-f]{2} ){1,16}) ", line):
                assert len(out[name]) == int(hit[1], 16)
                out[name].extend(bytes.fromhex(hit[2]))
    return {k: [x for x, in iter_unpack("<I", v)] for k, v in out.items()}


def trace(code, m, width):
    """Follow counters in the emitted words. Width zero means pack."""
    pc = rem = cond = 0
    count = Counter()
    seen = set()
    while True:
        assert 0 <= pc < len(code) and count["total"] < 100000
        w = code[pc]
        assert w
        seen.add(pc)
        count["total"] += 1
        dest = pc+1
        op = w & 0xffe0fc00
        if w == 0xd65f03c0:
            return count, seen
        if w >> 26 == 5:
            dest = pc+signed(w, 26)
        elif w >> 24 == 0x54:
            if {1: cond != 0, 3: cond < 0}[w & 15]:
                dest = pc+signed(w >> 5, 19)
        elif w >> 24 == 0xb4:
            assert w & 31 == 2+bool(width)
            if m == 0:
                dest = pc+signed(w >> 5, 19)
        elif w in (0xf100405f, 0xf100407f):
            cond = m-16
        elif w in (0xd1004042, 0xd1004063):
            m -= 16
        elif w == 0xb27d03e3:
            rem = 8
        elif w == 0xf1000463:
            rem -= 1
            cond = rem
        elif op in (0x4e809400, 0x4e80a400):
            assert width == (1 if op == 0x4e809400 else 2)
            count["mac"] += 1
        elif op in (0x4de0ec00, 0x4cc08000):
            count["b_read"] += 32
        elif w == 0x4cdf2028:
            count["a_read"] += 64
        elif w >> 22 == 0xad400000 >> 22:
            count["a_read"] += 32
        elif w >> 22 == 0x3dc00000 >> 22:
            count["a_read"] += 16
        elif op in (0x4c802800, 0x4c800c00):
            count["write"] += 64
        elif op in (0x4c80a800, 0x4c808c00) or w >> 22 == 0xad000000 >> 22:
            count["write"] += 32
        pc = dest


def check():
    for balanced in (False, True):
        xyz = set()
        for xs in product((-1, 0, 1), repeat=4):
            p = byte(xs, balanced)
            xyz.add(signed(p))
            for b in range(-128, 128):
                assert recover([p], [b], balanced) == tuple(v*b for v in xs)
        assert len(xyz) == 81
        assert (min(xyz), max(xyz)) == ((-85, 85) if balanced else (-64, 106))
    fingerprint = digest()
    assert fingerprint == "112bb3d040c6b81fe5f308c2763a3617ae22553c846339faf501f017e3e2bb15"
    print("core SHA-256", fingerprint)
    obj = assemble()
    assert len(obj) == 6
    for name, code in obj.items():
        width = 0 if name.endswith("NEON") else 1 if name.endswith("One") else 2
        seen = set()
        for m in (8, 16, 24, 32, 40, 64, 128):
            p = price(m, width or 1, name.startswith("signed"))
            count, hit = trace(code, m, width)
            seen |= hit
            if width:
                keys = ("total", "a_read", "b_read", "write", "mac")
                assert count == Counter({k: p[k] for k in keys}), (name, m, count, p)
            else:
                assert count == Counter(total=p["prep"], a_read=128*m, write=32*m), (
                    name, m, count, p)
        assert seen == {i for i, w in enumerate(code) if w}
        print(name, len(seen), "instruction positions")
    minimum = 10**9
    for m in range(1, 4097):
        for n in (1, 2):
            a, b = price(m, n), price(m, n, True)
            assert (a["total"] > b["total"]) == (m >= 8)
            assert a["b_read"] == b["b_read"] == 128*n*(1+int(m > 8 and m % 8 != 0))
            if n == 2 and m >= 8:
                minimum = min(minimum, tail_mul(m, n)["total"]-b["total"])
            if n == 1 and m >= 16:
                prior = row_price(m)["total"]
                delta = b["total"]-prior
                expensive = {4: 2, 5: 28, 7: 8, 13: 8}
                if m % 16 in expensive:
                    assert delta == expensive[m % 16]
                else:
                    assert delta < 0
    assert minimum == 28
    print("m prep.a prep.b 1.a 1.b 2.a 2.b")
    for m in (1, 7, 8, 9, 16, 17, 24, 32, 509, 4096):
        print(m, *(price(m, 1, x)["prep"] for x in (False, True)),
              *(price(m, n, x)["total"] for n in (1, 2) for x in (False, True)))


if __name__ == "__main__":
    check()
