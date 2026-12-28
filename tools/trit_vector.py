"""Exact two-bit K128 representation and A64 panel accounting. No timers."""
import os
import re
import subprocess
from collections import Counter
from hashlib import sha256
from itertools import product
from pathlib import Path
from struct import iter_unpack, pack

ROOT = Path(__file__).resolve().parents[1]
ASM = ROOT/"internal/tritvector/vector_arm64.s"
CASES = (1, 2, 3, 4, 7, 8, 9, 13, 16, 17, 31, 33, 257)


def sample(m):
    # This small deterministic generator matches TestProducts in Go.
    seed = 0x7c6431eb
    rows = []
    for i in range(m):
        row = []
        for _ in range(128):
            seed = (1664525*seed+1013904223) % (1 << 32)
            row.append(i-1 if i < 3 else (seed >> 8) % 3 - 1)
        rows.append(row)
    b = [(-128, 127, (37*j+147) % 256-128, (-47*j) % 256-128) for j in range(128)]
    return rows, b


def byte(row, base):
    return sum((row[base+16*q] % 4) << (6-2*q) for q in range(4))


def encode(rows):
    if not 1 <= len(rows) <= 4096 or not all(
            len(row) == 128 and all(v in (-1, 0, 1) for v in row) for row in rows):
        raise ValueError("not a ternary panel")
    return bytes(byte(row, block+j)
                 for pair in range(0, len(rows), 2)
                 for block in (0, 8, 64, 72)
                 for row in rows[pair:pair+2] for j in range(8))


def fields(x):
    # Reserved field 10 must never turn into an ordinary nonzero value.
    for shift in (6, 4, 2, 0):
        bits = (x >> shift) & 3
        if bits == 2:
            raise ValueError("invalid trit")
        yield bits if bits < 2 else -1


def check_product(rows, b, data):
    m = len(rows)
    assert len(data) == 32*m
    decoded = [[None]*128 for _ in rows]
    dst = [[0]*4 for _ in rows]
    # Assign each wire byte to its row and four trits. Use a direct
    # signed 8-product dot per row/column, accumulating in Python ints.
    for addr in range(0, len(data), 8):
        pair = 2*(addr//64)
        n = min(2, m-pair)
        t, side = divmod((addr//8) % 8, n)
        i = pair+side
        for q, a in enumerate(zip(*(fields(v) for v in data[addr:addr+8]))):
            base = (t//2)*64+(t % 2)*8+16*q
            decoded[i][base:base+8] = a
            for lane, v in enumerate(zip(*b[base:base+8])):
                dst[i][lane] += sum(x*y for x, y in zip(a, v))
                assert abs(dst[i][lane]) <= 16384
    assert decoded == rows
    cols = tuple(zip(*b))
    expect = [[sum(x*y for x, y in zip(row, col)) for col in cols] for row in rows]
    assert expect == dst
    return b"".join(pack("<4i", *row) for row in dst)


def price(m, arch="native"):
    """Charge assembly only. right is fused B load/zip, not an extra sweep."""
    if not 1 <= m <= 4096:
        raise ValueError("shape")
    if arch == "native":  # Both I8MM and DotProd available.
        arch = "mulDot" if m == 1 else "mulI8MM"
    a, rem = divmod(m, 8)
    b, c, d = rem >> 2, (rem >> 1) & 1, rem & 1
    g = (m+1)//2
    if arch == "mulI8MM":
        g = a+b+c+d
        total = 10+321*a+184*b+125*c+120*d
        mac = 16*(m+d)
    elif arch == "mulDot":
        total = 76 if m == 1 else 7+138*(m//2)+128*d
        mac = 32 if m == 1 else 64*g
    elif arch == "mulNEON":
        total = 5+206*(m//2)+194*d
        mac = 128*g
    else:
        raise ValueError("unknown architecture")
    right = (40 if arch == "mulI8MM" else 8)*g
    return dict(left=32*m, table=0, extra=0, a_read=32*m, b_read=512*g,
                write=16*m, right=right, scan=total-right, total=total, mac=mac,
                groups=g, prep=21+60*(m//2)+26*d)


def assemble():
    inc = Path(subprocess.check_output(["go", "env", "GOROOT"], text=True).strip())/"pkg/include"
    text = subprocess.check_output(["go", "tool", "asm", "-S", "-I", str(inc),
                                    "-o", os.devnull, str(ASM)], text=True,
                                   env=dict(os.environ, GOARCH="arm64"))
    routines = {}
    for line in text.splitlines():
        if " STEXT " in line:
            name = line.split()[0].split(".")[-1]
            routines[name] = bytearray()
        if hit := re.match(r"\s+0x(\w+) ((?:[0-9a-f]{2} ){1,16}) ", line):
            assert len(routines[name]) == int(hit[1], 16)
            routines[name].extend(bytes.fromhex(hit[2]))
    return {k: [x for (x,) in iter_unpack("<I", v)] for k, v in routines.items()}


def signed(x, n):
    return (x % (1 << n) ^ (1 << (n-1)))-(1 << (n-1))


def trace(name, code, m):
    """Walk actual branch instructions, scalar loop counters and transfers.
    SIMD values themselves are checked by the native Go tests.
    """
    regs = [0]*32
    regs[2 if name == "packNEON" else 3] = m
    stats = Counter()
    seen = set()
    pc = cmp = 0
    while True:
        assert 0 <= pc < len(code) and stats["total"] < 100000
        ins = code[pc]
        assert ins != 0
        seen.add(pc)
        stats["total"] += 1
        to = pc+1
        if ins == 0xd65f03c0:
            break
        if ins >> 26 == 0b000101:                         # B
            to = pc+signed(ins, 26)
        elif ins >> 24 == 0x54:                          # B.cond
            if {0: cmp == 0, 1: cmp != 0, 3: cmp < 0}[ins & 15]:
                to = pc+signed(ins >> 5, 19)
        elif ins >> 24 == 0xb4:                          # CBZ
            if regs[ins & 31] == 0:
                to = pc+signed(ins >> 5, 19)
        elif ins == 0xb27f03e4:                          # MOVD $2, R4
            regs[4] = 2
        elif ins >> 24 in (0xd1, 0xf1):                  # SUB, SUBS, CMP
            value = regs[(ins >> 5) & 31]-((ins >> 10) & 4095)
            if (ins & 31) != 31:
                regs[ins & 31] = value
            if ins >> 24 == 0xf1:
                cmp = value
        elif ins == 0x4cdf0050:
            stats["b_read"] += 64
            stats["right"] += 1
        elif ins & 0xffe0fc00 in (0x4ec03800, 0x4ec07800) and name == "mulI8MM":
            # Only the four right-column combinations use sources V16..V19.
            if 16 <= ((ins >> 5) & 31) < 20:
                stats["right"] += 1
        elif ins in (0x4cdf2020, 0x4cdf2064):
            stats["a_read"] += 64
        elif ins >> 24 == 0xad or ins == 0x4cdfa028:
            stats["a_read"] += 32
        elif ins == 0x3cc1042a:
            stats["a_read"] += 16
        elif ins in (0xfc408428, 0xfc408429):
            stats["a_read"] += 8
        elif ins in (0x4c9fa010, 0x4c9fa818):
            stats["write"] += 32
        elif ins & 0xffffffe0 == 0x3c810400:
            stats["write"] += 16
        elif ins & 0xffe0fc00 in (0x4e80a400, 0x4e809400, 0x0e208000, 0x4e208000):
            stats["mac"] += 1
        pc = to
    return stats, seen


def check():
    for values in product((-1, 0, 1), repeat=4):
        row = [v for v in values for _ in range(16)]
        assert tuple(fields(byte(row, 0))) == values
    results = sha256()
    for m in CASES:
        rows, b = sample(m)
        data = encode(rows)
        results.update(data)
        results.update(check_product(rows, b, data))
    print("wire and output", results.hexdigest())
    assert results.hexdigest() == "53b782a5fe79d46aa25bdd8f5f9b3bb599f9e88addc106acacbf2bb240014bce"
    routines = assemble()
    assert set(routines) == {"packNEON", "mulI8MM", "mulDot", "mulNEON"}
    for name, code in routines.items():
        coverage = set()
        for m in (*range(1, 25), 127, 128):
            p = price(m, name if name != "packNEON" else "native")
            got, seen = trace(name, code, m)
            coverage |= seen
            want = (dict(total=p["prep"], a_read=m*128, write=m*32) if name == "packNEON"
                    else {k:p[k] for k in ("total", "mac", "right", "a_read", "b_read", "write")})
            assert got == want, (name, m, got, want)
        assert coverage == {i for i, ins in enumerate(code) if ins}
        print(name, len(coverage), "unique positions")
    print("rows pack I8MM SDOT widening nativeB nativeC")
    for m in (1, 2, 3, 4, 6, 7, 8, 9, 128, 4096):
        p = price(m)
        print(m, p["prep"], *(price(m, arch)["total"] for arch in ("mulI8MM", "mulDot", "mulNEON")),
              p["b_read"], p["write"])


if __name__ == "__main__":
    check()
