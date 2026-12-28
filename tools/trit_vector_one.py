"""Independent one- and two-column panel checks, without timing."""
import os
import re
import subprocess
from collections import Counter
from hashlib import sha256
from struct import iter_unpack, pack

from trit_vector import CASES, ROOT, encode, fields, sample, signed


def price(m, n=1, arch="native"):
    """Assembly-only costs. Native assumes I8MM and ASIMDDP, like the host."""
    if not 1 <= m <= 4096 or n not in (1, 2):
        raise ValueError("panel shape")
    if arch == "native":
        arch = ("oneDot" if n == 1 else ("twoDot" if m == 1 else "twoMM"))
    if not arch.startswith("one" if n == 1 else "two"):
        raise ValueError("width mismatch")
    a, r = divmod(m, 8)
    p, d = divmod(m, 2)
    b, c = r >> 2, (r >> 1) & 1
    if arch == "oneDot":
        total = 37 if m == 1 else 15+196*a+98*b+57*c+53*d
        right = 2 if m == 1 else 4
        mac = 8 if m == 1 else 8*(m+d)
    elif arch == "oneNEON":
        total, right, mac = 9+74*p+71*d, 4, 32*(p+d)
    elif arch == "twoMM":
        total = 33+194*a+97*b+56*c+52*d
        right, mac = 24, 8*(m+d)
    elif arch == "twoDot":
        total, right, mac = 13+78*p+39*d, 8, 16*m
    elif arch == "twoNEON":
        total, right, mac = 13+112*p+57*d, 8, 32*m
    else:
        raise ValueError("unknown architecture")
    return dict(left=32*m, table=0, extra=0, a_read=32*m, b_read=128*n, write=4*m*n,
                right=right, scan=total-right, total=total, mac=mac)


def check_product(rows, b, data):
    """Arithmetic on octets of the saved layout, independently of ARM code."""
    m, n = len(rows), len(b[0])
    dst = [[0]*n for _ in rows]
    for pos in range(0, len(data), 8):
        top, block = divmod(pos//8, 8)
        side = min(2, m-2*top)
        code, row = divmod(block, side)
        for q, x in enumerate(zip(*(fields(v) for v in data[pos:pos+8]))):
            start = 64*(code//2)+8*(code % 2)+16*q
            for j, col in enumerate(zip(*b[start:start+8])):
                dst[2*top+row][j] += sum(u*v for u, v in zip(x, col))
    exact = [[sum(u*v for u, v in zip(x, col)) for col in zip(*b)] for x in rows]
    assert dst == exact
    return b"".join(pack("<i", x) for row in dst for x in row)


def digest():
    h = sha256()
    for m in CASES:
        rows, b4 = sample(m)
        data = encode(rows)
        h.update(data)
        for b in ([(j*37 % 256-128,) for j in range(128)], [v[2:] for v in b4]):
            h.update(check_product(rows, b, data))
    return h.hexdigest()


def assemble(stem):
    inc = ROOT/"internal"/"tritvector"/(stem+"_arm64.s")
    headers = subprocess.check_output(["go", "env", "GOROOT"], text=True).strip()+"/pkg/include"
    text = subprocess.check_output(["go", "tool", "asm", "-S", "-I", headers, "-o",
                                    os.devnull, str(inc)], env=dict(os.environ, GOARCH="arm64"),
                                   text=True)
    blobs = {}
    for line in text.splitlines():
        if " STEXT " in line:
            name = line.split()[0].split(".")[-1]
            blobs[name] = bytearray()
        if hit := re.match(r"\s+0x(\w+) ((?:[0-9a-f]{2} ){1,16}) ", line):
            assert len(blobs[name]) == int(hit[1], 16)
            blobs[name].extend(bytes.fromhex(hit[2]))
    return {k: [x for (x,) in iter_unpack("<I", data)] for k, data in blobs.items()}


def trace(name, code, m):
    """Use the emitted branch words and track explicit data transfers."""
    seen, left = set(), set()
    count = Counter()
    rows, pc, cond, base = m, 0, 0, 0

    def take(start, size):
        assert (start | size) % 8 == 0
        for x in range(start, start+size, 8):
            assert x not in left and 0 <= x < 32*m
            left.add(x)
        count["a_read"] += size

    while True:
        assert 0 <= pc < len(code) and count["total"] < 100000
        ins = code[pc]
        assert ins
        seen.add(pc)
        count["total"] += 1
        to = pc+1
        if ins == 0xd65f03c0:
            break
        if ins >> 26 == 0b000101:
            to = pc+signed(ins, 26)
        elif ins >> 24 == 0x54:
            if {0: cond == 0, 1: cond != 0, 3: cond < 0}[ins & 15]:
                to = pc+signed(ins >> 5, 19)
        elif ins >> 24 == 0x36:                          # TBZ
            assert (ins & 31) == 3
            if not rows & (1 << ((ins >> 19) & 31)):
                to = pc+signed(ins >> 5, 14)
        elif ins >> 24 == 0xb4:
            assert (ins & 31) == 3
            if rows == 0:
                to = pc+signed(ins >> 5, 19)
        elif ins >> 24 in (0xd1, 0xf1):
            assert ((ins >> 5) & 31) == 3
            val = rows-((ins >> 10) & 4095)
            if (ins & 31) != 31:
                rows = val
            if ins >> 24 == 0xf1:
                cond = val
        elif ins >> 24 == 0x91:
            assert ins & 1023 == 33
            base += (ins >> 10) & 4095
        elif ins & 0xffffffe0 in (0x4dffec40, 0x4cdf8040):
            count["b_read"] += 32
            count["right"] += 1
        elif ins in (0x4cdf2050, 0x4c402054):
            count["b_read"] += 64
            count["right"] += 1
        elif ins & 0xffffffe0 in (0x4ec13800, 0x4ec17800):
            assert name == "twoMM"
            count["right"] += 1
        elif ins >> 24 in (0xad, 0x6d):
            scale = 16 if ins >> 24 == 0xad else 8
            take(base+scale*signed(ins >> 15, 7), 2*scale)
        elif ins == 0x4cdfa024:
            take(base, 32)
            base += 32
        elif ins in (0x3cc10426, 0x3dc00026):
            take(base, 16)
            base += 16 if ins == 0x3cc10426 else 0
        elif ins == 0x4c9f2800:
            count["write"] += 64
        elif ins in (0x4c9fa80c, 0x4c9fa800):
            count["write"] += 32
        elif ins == 0x3c81040c:
            count["write"] += 16
        elif ins in (0xfc00840c, 0xfd00000c):
            count["write"] += 8
        elif ins == 0xbd00000c:
            count["write"] += 4
        elif ins & 0xffe0fc00 in (0x4e80a400, 0x4e809400, 0x0e208000, 0x4e208000):
            count["mac"] += 1
        pc = to
    assert len(left) == 4*m
    return count, seen


def check():
    code = {**assemble("one"), **assemble("two")}
    assert set(code) == {"oneDot", "oneNEON", "twoMM", "twoDot", "twoNEON"}
    for name, words in code.items():
        n = 1 if name.startswith("one") else 2
        visited = set()
        for m in (*range(1, 25), 127, 128):
            got, seen = trace(name, words, m)
            visited |= seen
            costs = price(m, n, name)
            want = {k:costs[k] for k in ("total", "right", "mac", "a_read", "b_read", "write")}
            assert got == want, (name, m, got, want)
        assert visited == {i for i, ins in enumerate(words) if ins}
        print(name, len(visited), "unique positions")
    key = digest()
    assert key == "2615f4995ab1884bae51cf7ac20608428708882d311ebd3bf4dd58b3405ba570"
    print("left and outputs", key)
    from trit_vector import price as four
    print("rows mul1 mul2 mul4")
    for m in (1, 2, 3, 4, 5, 6, 7, 8, 9, 128, 4096):
        print(m, price(m)["total"], price(m, 2)["total"], four(m)["total"])


if __name__ == "__main__":
    check()
