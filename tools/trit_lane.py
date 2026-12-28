"""Exact integer checks for the scaled-field 2-bit column reader."""
import os
import re
import subprocess
from collections import Counter
from itertools import product
from pathlib import Path
from struct import pack, unpack, iter_unpack

ROOT = Path(__file__).resolve().parents[1]


def price(m, dup=False):
    if not 1 <= m <= 4096:
        raise ValueError("rows")
    a, rem = divmod(m, 8)
    b, c, d = rem >> 2, rem >> 1 & 1, rem & 1
    extra = (32*(a+b+c)) if dup else 0
    total = 27+154*a+74*b+77*c+27*d+extra
    refs = 64*a+32*b+32*c+8*d
    return dict(left=32*m, table=0, extra=0, a_read=32*m, b_read=128, write=4*m,
                right=12, scan=total-12, total=total, dup=extra, mac=6+refs,
                masks=refs, folds=6*a+3*(b+c+d), prep=22+126*(m//4)+62*c+31*d)


def row_price(m):
    if not 1 <= m <= 4096:
        raise ValueError("rows")
    q, n = divmod(m, 16)
    if not q:
        return dict(price(n), shifts=0)
    total = 24+255*q
    row = dict(left=512*q, table=0, extra=0, a_read=512*q, b_read=128, write=64*q,
               right=16, scan=total-16, total=total, dup=0, mac=8+128*q, masks=96*q,
               shifts=3*q, folds=0, prep=18+612*q)
    if n:
        for key, value in price(n).items():
            row[key] += value
    return row


def signed(x, bits=8):
    x %= 1 << bits
    return x-(1 << bits) if x >= 1 << (bits-1) else x


def encode(rows):
    if not 1 <= len(rows) <= 4096 or any(len(row) != 128 or
            any(x not in (-1, 0, 1) for x in row) for row in rows):
        raise ValueError("left")
    data = bytearray()
    i = 0
    while i < len(rows):
        n = max(x for x in (4, 2, 1) if x <= len(rows)-i)
        for t in range(0, 32, 4):
            for row in rows[i:i+n]:
                for j in range(t, t+4):
                    data.append((21+row[j]+4*row[j+32]+16*row[j+64]+64*row[j+96]) % 256)
        i += n
    return bytes(data)


def encode_tiles(rows):
    n = len(rows)//16*16
    data = bytearray()
    for i in range(0, n, 16):
        for block in range(0, 128, 4):
            for r in range(4):
                for k in range(block, block+4):
                    x = sum(rows[i+r+4*q][k]*4**q for q in range(4))
                    data.append((21+x) % 256)
    if n != len(rows):
        data.extend(encode(rows[n:]))
    return bytes(data)


def algebra():
    values = set()
    for digits in product((-1, 0, 1), repeat=4):
        byte = (21+sum(v*4**q for q, v in enumerate(digits))) % 256
        values.add(byte)
        terms = tuple(signed(byte & (3 << (2*q))) for q in range(4))
        assert terms == tuple((v+(q < 3))*4**q for q, v in enumerate(digits))
        for coeff in (-128, -1, 0, 1, 127):
            x = [32*coeff*t for t in terms]
            x[0] -= 96*coeff
            for q in (3, 2, 1):
                assert x[q] % 4 == 0
                x[q-1] += x[q]//4
            assert x[0] == 32*sum(digits)*coeff
    assert len(values) == 81


def assemble():
    result = {}
    headers = subprocess.check_output(["go", "env", "GOROOT"], text=True).strip()+"/pkg/include"
    for stem in ("lane", "dup", "rows"):
        path = ROOT/"internal"/"tritlane"/(stem+"_arm64.s")
        listing = subprocess.check_output(["go", "tool", "asm", "-S", "-I", headers, "-o",
                                          os.devnull, str(path)], env=dict(os.environ, GOARCH="arm64"),
                                         text=True)
        for line in listing.splitlines():
            if " STEXT " in line:
                name = line.split()[0].split(".")[-1]
                result[name] = bytearray()
            if match := re.match(r"\s+0x(\w+) ((?:[0-9a-f]{2} ){1,16}) ", line):
                assert len(result[name]) == int(match[1], 16)
                result[name].extend(bytes.fromhex(match[2]))
    return {k:[x for (x,) in iter_unpack("<I", data)] for k, data in result.items()}


def ints(v):
    return unpack("<4i", v)


def lanes(xs):
    return pack("<4i", *xs)


def run(code, rows, b, dup, tiles=False):
    """Interpret the emitted A64 instructions for this kernel only."""
    m = len(rows)
    data = encode_tiles(rows) if tiles else encode(rows)
    rhs = bytes(x & 255 for x in b)
    outputs = bytearray()
    reg = [0]*32
    reg[3] = m
    vec = [bytes([0xbd])*16 for _ in range(32)]
    used, seen = set(), set()
    pc = cmp = 0
    stats = Counter()

    def grab(pos, size):
        assert 0 <= pos <= len(data)-size and not (size | pos) & 7
        stats["a_read"] += size
        for i in range(pos, pos+size, 8):
            assert i not in used
            used.add(i)
        return data[pos:pos+size]

    def store(pos, buf):
        assert pos == len(outputs) and pos+len(buf) <= 4*m
        outputs.extend(buf)
        stats["write"] += len(buf)

    while True:
        assert 0 <= pc < len(code) and stats["total"] < 100000
        ins = code[pc]
        seen.add(pc)
        stats["total"] += 1
        to = pc+1
        d, n, r = ins & 31, (ins >> 5) & 31, (ins >> 16) & 31
        op3 = ins & 0xffe0fc00
        if ins == 0xd65f03c0:                            # RET
            break
        if ins >> 26 == 0b000101:
            to = pc+signed(ins, 26)
        elif ins >> 24 == 0x54:
            if {3:cmp < 0, 1:cmp != 0}[ins & 15]:
                to = pc+signed(ins >> 5, 19)
        elif ins >> 24 == 0x36:
            if not reg[d] & (1 << ((ins >> 19) & 31)):
                to = pc+signed(ins >> 5, 14)
        elif ins >> 24 == 0xf9:                         # Four ABI loads
            assert d in range(4) and n == 31
        elif ins >> 24 == 0xf1:
            cmp = reg[n]-((ins >> 10) & 4095)
            if d != 31:
                reg[d] = cmp
        elif ins >> 24 in (0x91, 0xd1):
            reg[d] = reg[n]+(1 if ins >> 24 == 0x91 else -1)*((ins >> 10) & 4095)
        elif ins & 0xfffffc00 in (0x4cdf2000, 0x4c402000):
            if n == 2:
                data4 = rhs[reg[n]:reg[n]+64]
                stats["b_read"] += 64
                assert len(data4) == 64
            else:
                data4 = grab(reg[n], 64)
            for j in range(4):
                vec[d+j] = data4[j*16:(j+1)*16]
            if ins >> 23 & 1:
                reg[n] += 64
        elif ins >> 24 == 0x6d or ins >> 24 == 0xad and ins >> 22 & 1:
            size = 8 if ins >> 24 == 0x6d else 16
            buf = grab(reg[n]+size*signed(ins >> 15, 7), size*2)
            vec[d] = buf[:size].ljust(16, b"\0")
            vec[(ins >> 10) & 31] = buf[size:].ljust(16, b"\0")
        elif ins == 0xad001000:
            store(reg[0], vec[0]+vec[4])
        elif ins == 0x4c9f2800:
            store(reg[0], b"".join(vec[:4]))
            reg[0] += 64
        elif ins in (0x3c810400, 0xfc008400, 0xbd000000):
            size = {0x3c810400:16, 0xfc008400:8, 0xbd000000:4}[ins]
            store(reg[0], vec[0][:size])
            reg[0] += size
        elif ins & 0xfff8fc00 == 0x4f00e400:           # MOVI
            vec[d] = bytes([((r & 7) << 5)+n])*16
        elif op3 == 0x4ea01c00:
            assert n == r
            vec[d] = vec[n]
        elif op3 == 0x4e201c00:
            vec[d] = bytes(x & y for x, y in zip(vec[n], vec[r]))
            stats["masks"] += 1
        elif ins & 0xfffffc00 == 0x4eb1b800:
            vec[d] = lanes((sum(ints(vec[n])), 0, 0, 0))
        elif op3 == 0x4ea08400:
            vec[d] = lanes(x+y for x, y in zip(ints(vec[n]), ints(vec[r])))
        elif op3 == 0x6ea08400:
            vec[d] = lanes(x-y for x, y in zip(ints(vec[n]), ints(vec[r])))
        elif op3 == 0x4f200400:
            shift = 32-r
            assert shift in (2, 4, 6) and all(x % (1 << shift) == 0 for x in ints(vec[n]))
            vec[d] = lanes(x >> shift for x in ints(vec[n]))
            stats["shifts"] += 1
        elif op3 == 0x4e000400:                         # DUP .4S
            i = (ins >> 19) & 3
            vec[d] = vec[n][4*i:4*i+4]*4
            stats["dup"] += d not in (27, 28)
        elif op3 == 0x4e809400 or ins & 0xffc0f400 == 0x4f80e000:
            rhs_bytes = vec[r]
            if ins >> 24 == 0x4f:                       # SDOT by element
                i = 2*((ins >> 11) & 1)+((ins >> 21) & 1)
                rhs_bytes = rhs_bytes[4*i:4*i+4]*4
            values = list(ints(vec[d]))
            for i, (x, y) in enumerate(zip(vec[n], rhs_bytes)):
                values[i//4] += signed(x)*signed(y)
            vec[d] = lanes(values)
            stats["mac"] += 1
        elif ins & 0xfffffc00 == 0x4f3e1400:
            assert all(x % 4 == 0 for x in ints(vec[n]))
            vec[d] = lanes(x+(y >> 2) for x, y in zip(ints(vec[d]), ints(vec[n])))
            stats["folds"] += 1
        else:
            raise AssertionError((pc, hex(ins)))
        pc = to
    assert len(used)*8 == len(data)
    exact = [sum(x*y for x, y in zip(row, b)) for row in rows]
    assert list(unpack("<"+str(m)+"i", outputs)) == exact
    costs = row_price(m) if tiles else price(m, dup)
    keys = ("a_read", "b_read", "write", "total", "mac", "folds", "masks", "dup", "shifts")
    assert all(stats[k] == costs.get(k, 0) for k in keys), stats
    return seen


def pack_cost(code, m):
    pc = 0
    steps = inner = last = 0
    remaining = m
    seen = set()
    while True:
        seen.add(pc)
        steps += 1
        word = code[pc]
        to = pc+1
        if word == 0xd65f03c0:
            return steps, seen
        if word >> 24 == 0x54:
            if {1:last != 0, 3:remaining < 4}[word & 15]:
                to = pc+signed(word >> 5, 19)
        elif word == 0xb27d03e3:
            inner = 8
        elif word == 0xf1000463:
            inner -= 1
            last = inner
        elif word == 0xf1004042:
            remaining -= 16
            last = remaining
        elif word >> 26 == 0b000101:
            to = pc+signed(word, 26)
        elif word >> 24 == 0xd1:
            remaining -= 4
        elif word >> 24 == 0x36 and not remaining & (1 << ((word >> 19) & 31)):
            to = pc+signed(word >> 5, 14)
        pc = to


def check():
    algebra()
    payload = assemble()
    assert set(payload) == {"dotLane", "dotDup", "packNEON", "tileDot", "tilePackNEON"}
    for name, code in payload.items():
        coverage = set()
        tiles = name.startswith("tile")
        for m in ((16, 32, 128) if tiles else (*range(1, 25), 127, 128)):
            if name.endswith("NEON"):
                steps, seen = pack_cost(code, m)
                assert steps == (row_price(m) if tiles else price(m))["prep"], (m, steps)
            else:
                rows = [[((i*13+11*k+3*i*k+k*k)%23)%3-1 for k in range(128)]
                        for i in range(m)]
                b = [signed(37*j-128) for j in range(128)]
                seen = run(code, rows, b, name == "dotDup", tiles)
            coverage |= seen
        if not name.endswith("NEON"):
            for v in (-1, 0, 1):
                run(code, [[v]*128]*(16 if tiles else 15), [-128]*128, name == "dotDup", tiles)
        assert coverage == {i for i, word in enumerate(code) if word}
        print(name, len(coverage), "unique positions")
    from trit_vector_one import price as previous
    # The finite domain also checks every break-even boundary quoted in
    # the note, including the tie at 80 rows after two right panels.
    for m in range(1, 4097):
        p, v = price(m), row_price(m)
        assert (p["a_read"], p["write"]) == (v["a_read"], v["write"]) == (32*m, 4*m)
        assert v["b_read"] == 128*(1+(m > 16 and bool(m % 16)))
        assert (p["total"] > previous(m)["total"]) == (m in (1, 2, 3, 6))
        if m >= 16:
            calls = (v["prep"]-p["prep"])//(p["total"]-v["total"])+1
            assert calls == (5 if 16 < m < 32 else 2 if m <= 64 and m % 16 == 0 else 3)
            assert (v["prep"]+2*v["total"] == p["prep"]+2*p["total"]) == (m == 80)
    print("rows old lane dup rows16")
    for m in (1, 2, 3, 4, 5, 6, 7, 8, 16, 17, 509, 4096):
        print(m, previous(m)["total"], price(m)["total"], price(m, True)["total"],
              row_price(m)["total"])


if __name__ == "__main__":
    check()
