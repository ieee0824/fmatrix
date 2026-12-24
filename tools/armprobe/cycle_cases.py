"""Synthetic and thresholded two-level matrices with independent integer answers."""
from array import array
from dataclasses import dataclass
import math
import random
import struct
import sys

if __package__:
    from . import columns
else:
    import columns

DENSE, DESCRIPTORS = 1, 2


@dataclass(frozen=True)
class Case:
    m: int
    k: int
    n: int
    kind: str

    @property
    def name(self):
        return f"{self.kind}-{self.m}x{self.k}x{self.n}"

    @property
    def flags(self):
        if self.kind in ("noise", "late", "mnist", "chess"):
            return DENSE
        if self.kind.startswith("virtual"):
            return DESCRIPTORS
        return DENSE | DESCRIPTORS


def cases(suite):
    if suite == "cycle-edge":
        return [Case(1, 1, 1, "stride"), Case(5, 2, 7, "extreme"), Case(3, 17, 5, "stride"),
                Case(13, 63, 9, "aligned"), Case(11, 315, 13, "shared"),
                Case(17, 253, 23, "coprime"), Case(7, 512, 19, "constant"),
                Case(17, 163, 19, "late"), Case(29, 63, 5, "noise")]
    if suite == "cycle-size":
        return [Case(32, k, 32, "stride") for k in (64, 256, 1024, 4096, 8192, 16384, 65536)]
    if suite == "cycle-width":
        return [Case(96, 4096, n, "stride") for n in (1, 2, 4, 16, 64)]
    if suite == "cycle-form":
        return [Case(32, 45045, 32, kind) for kind in
                ("stride", "aligned", "common", "shared", "coprime", "noise", "late")]
    if suite == "cycle-public":
        return [Case(128, 784, 16, "mnist"), Case(256, 36, 64, "chess")]
    if suite == "cycle-prime":
        return [Case(64, 65537, 64, "stride")]
    if suite == "cycle-virtual":
        return [Case(33, 2**31-1, 31, "virtual"), Case(64, 2**30, 49, "virtual-shared")]
    raise ValueError(f"unknown cycle suite {suite}")


def unit(start, period):
    a = start % period
    while math.gcd(a, period) != 1:
        a = (a+1) % period
    return a


def descriptor(c, side, i):
    k = c.k
    if c.kind == "extreme":
        return 1, i % 2, 1, 2**31-1, -2**31+side
    if c.kind == "constant":
        return 0, (i*29) % k, k//3, i-13, -i-1
    if c.kind == "stride" and k == 65537:
        return (22001+(119*i+71*side) % 21000, (197*i*i+1781*i+997*side) % k,
                22011+(739*i+947*side) % 21000, 1100+11*i+103*side, -501+7*i+31*side)
    period = k
    if c.kind == "shared":
        period = k//(5 if side else 7)
    if c.kind == "virtual-shared":
        period = k >> (i % 9+side)
    if c.kind == "coprime":
        period = (11 if k == 253 else 315) if not side else (23 if k == 253 else 143)
    scale = k//period
    a = unit(period//3+71*side+119*i, period)
    if c.kind == "aligned":
        a = 1
    if c.kind == "common":
        a = unit(k//3+17, k)
    width = (period//4 + (739*i+947*side) % max(1, period//2)) * scale
    offset = (197*i*i+1781*i+997*side) % k
    if i % 3 == 0:
        offset -= k
    step = a*scale
    if i % 4 == 3:
        step -= k
    return step, offset, width, 711+i+side, -977+3*i-side


def expand(x, k):
    step, phase, width, inside, outside = x
    return array("i", (inside if (step*t+phase) % k < width else outside for t in range(k)))


def data(c):
    xs = [descriptor(c, 0, i) for i in range(c.m)]
    ys = [descriptor(c, 1, j) for j in range(c.n)]
    if c.flags == DESCRIPTORS:
        return xs, ys, [], []
    if c.kind in ("mnist", "chess"):
        rows = columns.public_rows(c.kind)
        threshold = 128 if c.kind == "mnist" else 1

        def binary(row):
            return array("i", (int(x >= threshold) for x in row))
        a = [binary(row) for row in rows[:c.m]]
        b = [binary(row) for row in rows[-c.n:]]
    elif c.kind == "noise":
        r = random.Random(12194+c.k)
        a = [array("i", (r.choice((41, -67)) for _ in range(c.k))) for _ in xs]
        b = [array("i", (r.choice((55, -101)) for _ in range(c.k))) for _ in ys]
    else:
        a, b = [expand(x, c.k) for x in xs], [expand(y, c.k) for y in ys]
        if c.kind == "late":
            # Not a three-element progression for these moduli.
            b[-1] = array("i", (int(t in (0, 1, 3)) for t in range(c.k)))
    return xs, ys, a, b


def floor_sum(n, m, a, b):
    total = 0
    while True:
        x, a = divmod(a, m)
        y, b = divmod(b, m)
        total += x*n*(n-1)//2+y*n
        if a*n+b < m:
            return total
        n, b = divmod(a*n+b, m)
        m, a = a, m


def reduce_pulse(x, k):
    a, b, u, inside, outside = x
    g = math.gcd(k, a)
    return k//g, a//g, b//g, (u+g-1-b % g)//g, inside-outside, outside


def implicit_dot(x, y, k):
    p, a, b, u, dx, x0 = reduce_pulse(x, k)
    q, c, e, v, dy, y0 = reduce_pulse(y, k)
    d = math.gcd(p, q)
    ax, u = divmod(u, d)
    ay, v = divmod(v, d)
    alpha = (c*pow(a, -1, d)) % d
    beta = (e-alpha*b) % d
    count = floor_sum(u, d, alpha, beta)-floor_sum(u, d, alpha, beta-v)
    fx = x0*(p//d)+dx*ax
    fy = y0*(q//d)+dy*ay
    return (k//math.lcm(p, q))*(fx*fy*d + dx*u*fy + dy*v*fx + dx*dy*count)


def mask(x):
    base, inside = min(x), max(x)
    raw = bytearray((len(x)+7)//8)
    for i, v in enumerate(x):
        if v != base:
            if v != inside:
                raise ValueError("more than two levels")
            raw[i//8] |= 1 << (i % 8)
    bits = int.from_bytes(raw, "little")
    return base, inside-base, bits, bits.bit_count()


def answers(c, xs, ys, a, b):
    if c.flags == DESCRIPTORS:
        return "floors", [implicit_dot(x, y, c.k) for x in xs for y in ys]
    out = []
    right = [mask(y) for y in b]
    for row in a:
        v, dv, x, nx = mask(row)
        for w, dw, y, ny in right:
            out.append(v*w*c.k + dv*nx*w + dw*ny*v + dv*dw*(x & y).bit_count())
    if c.m*c.n*c.k <= 2**21:
        direct = [sum(u*v for u, v in zip(x, y, strict=True)) for x in a for y in b]
        if direct != out:
            raise ValueError("direct reference mismatch")
        oracle = "scalar"
    else:
        oracle = "mask"
    if c.flags & DESCRIPTORS:
        check = [implicit_dot(x, y, c.k) for x in xs for y in ys]
        if check != out:
            raise ValueError("periodic identity mismatch")
    return oracle, out


def encode(c):
    if sys.byteorder != "little" or array("i").itemsize != 4:
        raise ValueError("host encoder requires little-endian int32")
    xs, ys, a, b = data(c)
    oracle, out = answers(c, xs, ys, a, b)
    buf = bytearray(32)
    if c.flags & DENSE:
        for row in a:
            buf.extend(row.tobytes())
        buf.extend(array("i", (v for row in zip(*b, strict=True) for v in row)).tobytes())
    if c.flags & DESCRIPTORS:
        for x in xs+ys:
            buf.extend(struct.pack("<5i", *x))
    buf.extend(struct.pack(f"<{len(out)}q", *out))
    struct.pack_into("<8I", buf, 0, len(buf), c.m, c.k, c.n, c.flags, 0, 0, 0)
    return buf, oracle


def build(path, suite):
    buf = bytearray(16)
    records = []
    for c in cases(suite):
        record, oracle = encode(c)
        records.append((c, oracle))
        buf.extend(record)
    if len(buf) > 96 << 20:
        raise ValueError("cyclic input too large")
    struct.pack_into("<4I", buf, 0, 0x31545943, len(buf), len(records), 0)
    path.write_bytes(buf)
    return records
