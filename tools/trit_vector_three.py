"""K=128 three-column and twelve-row controls, without timing."""
from collections import Counter
from hashlib import sha256
import os
from struct import pack

from trit_vector import CASES, ROOT, encode, fields, price as original4, sample, signed
from trit_vector_one import assemble


EXPECTED = "0d38cd801128ab08447dda04f89fc29e1488252e25e306122e613117e2323be1"


def price(m, arch="native"):
    """ARM64 instruction positions, with both optional features on native."""
    if not 1 <= m <= 4096:
        raise ValueError("panel height")
    if arch == "native":
        arch = "threeDot" if m == 1 else "threeMM"
    p, odd = divmod(m, 2)
    if arch == "threeMM":
        total, right, mac = 29+78*p+73*odd, 24, 32*(p+odd)
    elif arch == "threeDot":
        total, right, mac = 13+49*m, 8, 24*m
    elif arch == "threeNEON":
        total, right, mac = 13+75*m, 8, 48*m
    else:
        raise ValueError("kernel")
    return dict(left=32*m, table=0, extra=0, a_read=32*m, b_read=384, write=12*m,
                right=right, scan=total-right, total=total, mac=mac, groups=1)


def wide_price(m):
    """The wide prefix and a possible ordinary suffix are separate calls."""
    if not 1 <= m <= 4096:
        raise ValueError("panel height")
    q, r = divmod(m, 12)
    out = dict(left=384*q, table=0, extra=0, a_read=384*q, b_read=512*q, write=192*q,
               right=40*q, scan=394*q+5*bool(q), total=434*q+5*bool(q), mac=192*q, groups=q)
    if r:
        suffix = original4(r)
        for key in out:
            out[key] += suffix[key]
    return out


def suffix_traffic(m, n, rows=4096):
    """Logical byte visits for only the last 3 columns, k=128, all tiles active.

    The comparison uses the original four-column kernel as the padded
    reference. The previous full output groups, if any, are common.
    """
    if m < 1 or n < 3 or n % 4 != 3 or not 1 <= rows <= 4096:
        raise ValueError("shape")
    sizes = [min(rows, m-first) for first in range(0, m, rows)]
    groups = sum(original4(t)["groups"] for t in sizes)
    padded = 32*m + (384+512) + 512*groups + (16+12+12)*m
    three = 32*m + 384*len(sizes) + 12*m
    if n > 3:
        three += 384+384+24*m
    return dict(groups=groups, tiles=len(sizes), padded=padded, three=three,
                saved=padded-three)


def lanes(rows, b, data):
    """Emulate every SMMLA, including the ignored products of column 2."""
    out = []
    for first in range(0, len(rows), 2):
        n = min(2, len(rows)-first)
        # V0,V1,V2,V3, each as [row 0 lo, row 0 hi, row 1 lo, row 1 hi].
        acc = [[0]*4 for _ in range(4)]
        for h in range(2):
            for q in range(4):
                start = 64*h+16*q
                x, y, z = zip(*b[start:start+16])
                for half in range(2):
                    u, v = x[8*half:8*half+8], y[8*half:8*half+8]
                    for r in range(n):
                        at = 32*first+n*(16*h+8*half)+8*r
                        a = [tuple(fields(code))[q] for code in data[at:at+8]]
                        for s, operand in enumerate(((u, v), (z[:8], z[8:]))):
                            for col, right in enumerate(operand):
                                acc[2*half+s][2*r+col] += sum(i*j for i, j in zip(a, right))
        for r in range(n):
            pos = 2*r
            row = (acc[0][pos]+acc[2][pos], acc[0][pos+1]+acc[2][pos+1],
                   acc[1][pos]+acc[3][pos+1])
            assert all(abs(x) <= 16384 for x in row)
            out.append(row)
    expected = [tuple(sum(a*v for a, v in zip(row, col)) for col in zip(*b)) for row in rows]
    assert out == expected
    return b"".join(pack("<3i", *r) for r in out)


def digest():
    h = sha256()
    for m in CASES:
        rows, b = sample(m)
        data = encode(rows)
        h.update(data)
        h.update(lanes(rows, [(x, z, w) for x, _, z, w in b], data))
        h.update(lanes(rows, [(-128, -128, -128)]*128, data))
    return h.hexdigest()


def trace(code, count, wide):
    """Follow machine-word control flow and check operand boundaries."""
    m = 12*count if wide else count
    bsize = 512 if wide else 384
    covered = bytearray(32*m)
    values = Counter()
    pc = base = bpos = condition = 0
    seen = set()

    def take(pos, size):
        assert 0 <= pos <= len(covered)-size and not any(covered[pos:pos+size])
        covered[pos:pos+size] = bytes([1])*size
        values["a_read"] += size

    while True:
        assert 0 <= pc < len(code) and code[pc] and values["total"] < 400000
        seen.add(pc)
        word = code[pc]
        values["total"] += 1
        step = pc+1
        if word == 0xd65f03c0:
            break
        if word >> 24 == 0x54:
            if {0: condition == 0, 1: condition != 0}[word & 15]:
                step = pc+signed(word >> 5, 19)
        elif word >> 24 == 0xf1:
            assert (word >> 5) & 31 == 3
            condition = count-((word >> 10) & 4095)
            if word & 31 != 31:
                count = condition
        elif word >> 24 == 0x91:
            assert word & 1023 == 33
            base += (word >> 10) & 4095
        elif word == 0xd1080042:
            assert wide and bpos == 512
            bpos = 0
        elif word >> 24 in (0xad, 0x6d):
            unit = 16 if word >> 24 == 0xad else 8
            assert (word >> 5) & 31 == 1
            take(base+unit*signed(word >> 15, 7), 2*unit)
        elif word & ~31 == 0x4cdf8c20:
            take(base, 32)
            base += 32
        elif word & ~31 in (0x4cdf4040, 0x4cdf0040):
            size = 64 if wide else 48
            bpos += size
            assert bpos <= bsize
            values["right"] += 1
            values["b_read"] += size
        elif word & 0xffe0fc00 in (0x4ec03800, 0x4ec07800):
            values["right"] += 1
        elif word & 0xffe0fc00 in (0x4e80a400, 0x4e809400, 0x0e208000, 0x4e208000):
            values["mac"] += 1
        elif word & ~31 == 0x4c9f8c00:
            assert wide
            values["write"] += 32
        elif word & 0xbfffffe0 in (0x0d9f8400, 0x0d9f8000):
            values["write"] += 8 if word & 0x400 else 4
        pc = step
    assert all(covered)
    return dict(values), seen


def verify():
    os.environ.setdefault("GOCACHE", str(ROOT/".local/cache-go"))
    routines = {**assemble("three"), **assemble("threewide")}
    assert set(routines) == {"threeMM", "threeDot", "threeNEON", "wideMM"}
    for name, code in routines.items():
        visited = set()
        wide = name == "wideMM"
        for n in (*range(1, 17), 33, 127, 257):
            got, seen = trace(code, n, wide)
            expected = wide_price(12*n) if wide else price(n, name)
            want = {k: expected[k] for k in ("right", "total", "a_read", "b_read", "write", "mac")}
            assert got == want, (name, n, got, want)
            visited |= seen
        assert visited == {i for i, word in enumerate(code) if word}
        print(name, "reachable", len(visited), "positions")
    result = digest()
    assert result == EXPECTED
    print("three-column digest", result)
    print("m,mul3,mul4,mul4Wide")
    for m in (1, 2, 3, 4, 5, 7, 8, 11, 12, 13, 16, 24, 32, 509, 4096):
        print(m, price(m)["total"], original4(m)["total"], wide_price(m)["total"], sep=",")
    for n in (3, 7, 11):
        for m in (7, 8, 16):
            for rows in (8, 16):
                info = suffix_traffic(m, n, rows)
                assert info["saved"] > 0
                print("last three", m, n, "rows", rows, info)


if __name__ == "__main__":
    verify()
