"""Small independent checks for RADIX_FAST.md, using only the standard library."""

from itertools import product
from math import gcd


def vote(h, g):
    return min(h, g - h), int(2 * h > g), int(2 * h < g)


def total(votes, factor=1):
    return tuple(factor * sum(items) for items in zip(*votes))


def edges(m):
    return [(u, v) for v in range(2, m + 1) if m % v == 0
            for u in range(1, v) if v % u == 0 and (u, v) != (1, m)]


def direct(x, u, v):
    r = v // u
    bins = [0] * r
    for t, bit in enumerate(x):
        bins[t // u % r] += bit
    return total(vote(h, len(x) // r) for h in bins), bins


def packed():
    for bits in product(range(2), repeat=8):
        x = int.from_bytes(bytes(bits), "little")
        assert (x * 0x0102040810204080 >> 56) & 255 == sum(
            bit << j for j, bit in enumerate(bits))
    for a, b, c, d in product(range(2), repeat=4):
        odd = a ^ b ^ c ^ d
        cross = (a ^ b) & (a ^ c) & ~(a ^ d)
        assert odd + 2 * cross == min((a ^ b) + (c ^ d), (a ^ c) + (b ^ d))
    unit = 0x0101010101010101
    for p in range(3, 128, 2):
        for j in range(p + 1):
            lanes = bytes((j + 17 * i) % (p + 1) for i in range(8))
            v = int.from_bytes(lanes, "little")
            mask = (((v | (128 * unit)) - (p // 2 + 1) * unit) & (128 * unit)) >> 7
            minority = v ^ ((v ^ (p * unit - v)) & (255 * mask))
            assert minority.to_bytes(8, "little") == bytes(min(h, p - h) for h in lanes)


def endpoints():
    for m in (4, 6, 8, 9, 12):
        pairs = edges(m)
        primes = {p for p in range(2, m) if m % p == 0
                  and all(p % j for j in range(2, p))}
        for x in product(range(2), repeat=m):
            errors = {(u, v): direct(x, u, v)[0][0] for u, v in pairs}
            assert min(errors.values()) == min(
                min(errors[p, m], errors[1, m // p]) for p in primes)


def powers(m, u, v, step, f):
    r, n = v // u, len(f)
    lo = max(u, step)
    d = max(1, min(v, n * step) // lo)
    bins = [0] * d
    for i, bit in enumerate(f):
        bins[i * step // lo % d] += bit
    e, o, z = total(vote(h, n // d) for h in bins)
    return (e * (m // n), o * (r // d), z * (r // d)), (
        lambda j: bins[j * u // lo % d] * ((m // r) // (n // d)))


def progression(t, delta, n, g):
    if delta < 0:
        t += (n - 1) * delta
        delta = -delta

    def at_most(a):
        if a < 2 * t:
            return 0
        return n if not delta else min(n, 1 + (a - 2 * t) // (2 * delta))

    def prefix(i):
        return i * t + delta * i * (i - 1) // 2

    z = at_most(g - 1)
    return 2 * prefix(z) + g * (n - z) - prefix(n), n - at_most(g), z


def circle(m, u, v, p, left, length):
    b, r = gcd(p, v), v // u
    d, mult = gcd(b, u), m // (p // b * v)
    base = length // b * u + u // b * (length % b)

    def h(s):
        # Only the small oracle expands the residual arc to individual sites.
        return mult * (base + sum((s + i - left) % b < length % b for i in range(u % b)))

    points = sorted({0, b, left % b, (left + length) % b,
                     (left - u) % b, (left + length - u) % b})
    parts = []
    for a, e in zip(points, points[1:]):
        t = (a + d - 1) // d * d
        n = (e - t + d - 1) // d
        if n:
            parts.append(progression(h(t), d * (h(a + 1) - h(a)), n, m // r))
    return total(parts, r // (b // d)), lambda j: h(j * u % b)


def compare(x, u, v, result):
    score, one = result
    m, r = len(x), v // u
    expected, bins = direct(x, u, v)
    assert score == expected and [one(j) for j in range(r)] == bins
    y, delta = list(x), {}
    for t in (1, 3):
        j = t // u % r
        delta[j] = delta.get(j, 0) + 1 - 2 * y[t]
        y[t] ^= 1
        cur = list(score)
        for slot, diff in delta.items():
            before, after = vote(one(slot), m // r), vote(one(slot) + diff, m // r)
            cur = [a + z - b for a, b, z in zip(cur, before, after)]
        assert tuple(cur) == direct(y, u, v)[0]


def check():
    packed()
    endpoints()
    count = 0
    for step in (1, 2, 4, 8):
        for f in product(range(2), repeat=4):
            x = [f[t // step % len(f)] for t in range(32)]
            for u, v in edges(len(x)):
                compare(x, u, v, powers(len(x), u, v, step, f))
                count += 1
    for m in (8, 12, 18, 24, 30):
        for p in range(1, m + 1):
            if m % p:
                continue
            for left in {0, 2 % p, p - 1}:
                for length in {0, 1, p // 2, p - 1, p}:
                    x = [int((t - left) % p < length) for t in range(m)]
                    for u, v in edges(m):
                        compare(x, u, v, circle(m, u, v, p, left, length))
                        count += 1
    print("PASS radix fast", count)


if __name__ == "__main__":
    check()
