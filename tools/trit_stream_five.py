"""Count and check the assembled Half87 one/two-column direct readers."""
import os
import re
import subprocess
from collections import Counter
from pathlib import Path
from struct import iter_unpack, pack

from trit_carry_one import ints, lanes, signed

ROOT = Path(__file__).resolve().parents[1]


def price(m, k, n, rows):
    """Main assembly call; left includes a non-overlapped two-bit tail."""
    if (m < 1 or not 128 <= k <= 65408 or k % 128 or
            n not in (1, 2) or rows not in (10, 40)):
        raise ValueError("shape")
    g, r = divmod(m, 10)
    a = g//4 if rows == 40 else 0
    h, t = g-4*a, k//32
    fixed = 11+2*(rows == 40)+int(a > 0) if g else 0
    if n == 1:
        total = fixed+a*(78+199*t)+h*(32+52*t)
        recoveries = 2*a+h
    else:
        total = fixed+a*(98+204*t)+h*(27+57*t)
        recoveries = g
    steps = g*(k//8)
    return dict(total=total, fixed=fixed, left=2*g*k+r*(k//4), table=0,
                a_read=2*g*k, b_read=(a+h)*n*k, passes=a+h, write=40*n*g,
                mac=5*steps, vmul=3*steps, vmls_byte=steps, shadd_byte=3*steps,
                shadd_int=3*recoveries, recoveries=recoveries, main40=a, main10=h)


def assemble():
    path = ROOT/"internal"/"tritcarry"/"stream_five_arm64.s"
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


def fixture(m, k, n):
    """Compute the reference before converting the five trits into one byte."""
    b = bytes((87*t+53*t*j+13*j+t//7-128) & 255 for t in range(k) for j in range(n))
    z = bytearray()
    dst = [0]*(m*n)
    for i in range(0, m, 10):
        for start in range(0, k, 8):
            for parity in range(2):
                for t in range(start, start+8):
                    pattern = (19*i+2*t+parity) % 243
                    value = 0
                    for j, factor in enumerate((1, 3, 9, 27, 87)):
                        digit = pattern % 3-1
                        pattern //= 3
                        value += factor*digit
                        for h in range(n):
                            dst[(i+2*j+parity)*n+h] += digit*signed(b[t*n+h])
                    z.append(value & 255)
    return z, b, pack(f"<{len(dst)}i", *dst)


def halves(xs, ys):
    nums = [x+y for x, y in zip(xs, ys)]
    assert all(x % 2 == 0 for x in nums)
    return [x//2 for x in nums]


def run(code, m, k, n, rows):
    """Execute only the emitted subset of A64. Pair and lane stores matter."""
    z, b, want = fixture(m, k, n)
    dst = bytearray()
    reg = [0]*32
    reg[3], reg[4], reg[7] = m, k, rows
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
            assert d in (0, 1, 2, 3, 4, 7) and x == 31
        elif w >> 24 in (0xd1, 0xf1):
            value = reg[x]-((w >> 10) & 4095)
            if d != 31:
                reg[d] = value
            if w >> 24 == 0xf1:
                flags = value
        elif w >> 24 == 0x54:
            if {1:flags != 0, 2:flags >= 0, 3:flags < 0}[w & 15]:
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
        elif w & 0xfff8fc00 == 0x4f00e400:
            vec[d] = bytes([32*(y & 7)+x])*16
        elif w == 0x4f000477:
            vec[23] = lanes([3]*4)
        elif op in (0x4de0ec00, 0x4cc08000):
            pos = reg[x]
            assert x == 5 and 0 <= pos <= len(b)-32
            if op == 0x4de0ec00:
                for j in range(4):
                    vec[d+j] = b[pos+8*j:pos+8*j+8]*2
            else:
                vec[d], vec[d+1] = b[pos:pos+32:2], b[pos+1:pos+32:2]
            c["b_read"] += 32
            reg[x] += 32
        elif op in (0x4ec03800, 0x4ec07800):
            lo = 0 if op == 0x4ec03800 else 8
            vec[d] = vec[x][lo:lo+8]+vec[y][lo:lo+8]
        elif op == 0x4cc02000:
            pos = reg[x]
            assert pos not in used and 0 <= pos <= len(z)-64 and pos % 64 == 0
            used.add(pos)
            for j in range(4):
                vec[d+j] = z[pos+16*j:pos+16*j+16]
            c["a_read"] += 64
            reg[x] += 64
        elif op == 0x4e209c00:
            vec[d] = bytes((u*v) & 255 for u, v in zip(vec[x], vec[y]))
            c["vmul"] += 1
        elif op == 0x6e209400:
            vec[d] = bytes((a-u*v) & 255 for a, u, v in zip(vec[d], vec[x], vec[y]))
            c["vmls_byte"] += 1
        elif op == 0x4e200400:
            vs = halves(map(signed, vec[x]), map(signed, vec[y]))
            vec[d] = bytes(v & 255 for v in vs)
            c["shadd_byte"] += 1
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
            vals = ints(vec[x])+ints(vec[y])
            vec[d] = lanes(vals[j]+vals[j+1] for j in range(0, 8, 2))
        elif op == 0x4ea00400:
            vec[d] = lanes(halves(ints(vec[x]), ints(vec[y])))
            c["shadd_int"] += 1
        elif op == 0x6ea08400:
            vec[d] = lanes(u-v for u, v in zip(ints(vec[x]), ints(vec[y])))
        elif op in (0x4ea09400, 0x6ea09400):
            direction = 1 if op == 0x4ea09400 else -1
            vec[d] = lanes(a+direction*u*v for a, u, v in
                           zip(ints(vec[d]), ints(vec[x]), ints(vec[y])))
        elif op == 0x4f200400:
            assert y == 24 and all(u % 256 == 0 for u in ints(vec[x]))
            vec[d] = lanes(v >> 8 for v in ints(vec[x]))
        elif op in (0x0da0a400, 0x4da0a400, 0x0d808400, 0x4d808400,
                    0x4c802800, 0x4c807800):
            assert x == 0 and reg[x] == len(dst)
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
    assert dst == want and len(used)*64 == len(z) and reg[5] == len(b)
    ref = price(m, k, n, rows)
    keys = ("total", "a_read", "b_read", "passes", "write", "mac", "vmul",
            "shadd_byte", "shadd_int", "vmls_byte")
    assert c == Counter({key:ref[key] for key in keys}), (m, k, n, rows, c, ref)
    return seen


def check():
    obj = assemble()
    for n, name in enumerate(("stream87One", "stream87Two"), 1):
        code = obj[name]
        seen = set()
        for m, k, rows in ((10, 128, 10), (30, 256, 40), (40, 128, 40),
                           (50, 128, 40), (70, 128, 40), (80, 256, 40),
                           (40, 384, 10), (100, 128, 40)):
            seen |= run(code, m, k, n, rows)
        assert seen == {i for i, w in enumerate(code) if w}
        print(name, len(seen), "instruction positions")
    print("m k one10 one40 two10 two40 passes10 passes40 (body only)")
    for m, k in ((10, 128), (30, 128), (40, 128), (70, 128), (80, 128),
                 (239, 128), (240, 128), (241, 128), (240, 8192), (240, 65408)):
        print(m, k, *(price(m, k, n, rows)["total"] for n in (1, 2)
                      for rows in (10, 40)),
              *(price(m, k, 1, rows)["passes"] for rows in (10, 40)))


if __name__ == "__main__":
    check()
