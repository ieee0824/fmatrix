"""Finite checks for affine repair, no input files or third-party modules."""
from fractions import Fraction as Q
from itertools import combinations, combinations_with_replacement, product
from math import lcm

M = 1 << 64
T = 1 << 16


def row(n, selected):
    s = set(selected)
    return tuple(int(i in s) for i in range(n))


def sub(a, b):
    return tuple(x - y for x, y in zip(a, b))


def signed(y):
    return (y + T // 2) % T - T // 2


def lanes(n):
    return [(-128, 127, (37 * i + 53) % 256 - 128,
             -128 if i % 2 else 127) for i in range(n)]


def dot(x, b):
    return tuple(sum(z * a for z, a in zip(x, lane)) for lane in zip(*b))


class Chart:
    """Store c + zH, J retained. The anchor used for the tests is binary."""

    def __init__(self, J, c, H, old=False):
        self.J, self.c, self.H = tuple(J), tuple(c), tuple(H)
        self.n = n = len(c)
        assert len(H) == len(J) <= 32 and n <= 96
        assert all(c[j] == 0 for j in J)
        assert all(H[a][j] == int(a == b)
                   for a in range(len(J)) for b, j in enumerate(J))
        self.fields, self.allowed = {}, [(0, 1)] * n
        self.weight, self.width = [0] * n, 0
        self.seed, self.bias = 0, 0
        for i in range(n):
            if i in J:
                continue
            D = lcm(Q(c[i]).denominator, *(Q(h[i]).denominator for h in H))
            assert D % 2 and D <= 65536
            C = int(c[i] * D)
            V = [int(h[i] * D) for h in H]
            L = C + sum(min(0, v) for v in V)
            U = C + sum(max(0, v) for v in V)
            assert L <= D and U >= 0
            bound = D + U - L + (abs(C) if old else 0)
            w = bound.bit_length()
            s = self.width
            self.fields[i] = D, C, V, U, s, (1 << w) - 1
            self.allowed[i] = -((-min(0, L)) // D), max(1, U // D)
            self.seed -= C << s
            self.bias += U << s
            self.weight[i] += D << s
            for j, v in zip(J, V):
                self.weight[j] -= v << s
            self.width += w
        assert self.width <= 64
        self.weight = [w % M for w in self.weight]
        self.seed %= M
        self.bias %= M

    def proxy(self, z):
        return tuple(c + sum(a * b for a, b in zip(z, v))
                     for c, v in zip(self.c, zip(*self.H) if self.H else [()] * self.n))

    def F(self, x):
        return (self.seed + sum(w * v for w, v in zip(self.weight, x))) % M

    def decode(self, x):
        # Only the XOR-free packed residual is required at evaluation time.
        packed = (self.F(x) + self.bias) % M
        h = [Q(0)] * self.n
        for i, (D, C, V, U, s, mask) in self.fields.items():
            e = ((packed >> s) & mask) - U
            assert e == D * x[i] - C - sum(v * x[j] for j, v in zip(self.J, V))
            h[i] = Q(e, D)
        assert tuple(h) == sub(x, self.proxy([x[j] for j in self.J]))
        assert (self.F(x) == 0) == (not any(h))
        # Unlike the integer two-exchange test, fractions require wrapping.
        b = lanes(self.n)
        def residue(q):
            return q.numerator * pow(q.denominator, -1, T) % T
        main = dot([residue(a - v) for a, v in zip(x, h)], b)
        corr = dot([residue(v) for v in h], b)
        assert tuple(signed(signed(a) + c) for a, c in zip(main, corr)) == dot(x, b)
        return h

    def candidates(self, x, integer, step, r):
        def valid(i, t):
            lo, hi = self.allowed[i] if integer else (0, 1)
            return lo <= x[i] + step * t <= hi
        singles = [i for i in range(self.n) if valid(i, 1)]
        yield from combinations(singles, r)
        if r == 2:
            yield from ((i, i) for i in range(self.n) if valid(i, 2))

    def solve(self, x, integer):
        f = self.F(x)
        if not f:
            return (), ()
        def key(pair):
            return sum(self.weight[i] for i in pair) % M
        for r in (1, 2):
            right = {}
            for b in self.candidates(x, integer, 1, r):
                right.setdefault(key(b), b)
            for a in self.candidates(x, integer, -1, r):
                b = right.get((key(a) - f) % M)
                if b is not None:
                    return a, b
        return None

    def check(self, x, integer, brute=True):
        self.decode(x)
        result = self.solve(x, integer)
        if brute:
            assert len(self.J) <= 12
            optimum = 3
            for z in product((0, 1), repeat=len(self.J)):
                y = self.proxy(z)
                if any(Q(v).denominator != 1 or
                       (not integer and v not in (0, 1)) for v in y):
                    continue
                e = sub(x, y)
                if sum(e) == 0:
                    optimum = min(optimum, sum(max(0, v) for v in e))
            assert (3 if result is None else len(result[0])) == optimum
        if result is None:
            return 3
        a, b = result
        assert len(a) == len(b) <= 2 and not (set(a) & set(b))
        y = tuple(v - a.count(i) + b.count(i) for i, v in enumerate(x))
        assert self.F(y) == 0 and y == self.proxy([y[j] for j in self.J])
        assert all(y[j] in (0, 1) for j in self.J)
        assert integer or all(t in (0, 1) for t in y)
        right = lanes(self.n)
        out = list(dot(y, right))
        assert max(map(abs, out)) <= 128 * (sum(x) + 4)
        for indices, sign in ((a, 1), (b, -1)):
            for i in indices:
                for j, v in enumerate(right[i]):
                    out[j] += sign * v
                    assert abs(out[j]) <= 128 * (sum(x) + 4)
        assert tuple(out) == dot(x, right)
        return len(a)


def test_fractional():
    # (z, 1-z, sum(z)/3, 1-sum(z)/3), all true rows have weight five.
    c = (0,) * 4 + (1,) * 4 + (0, 1)
    H = [row(4, [i]) + tuple(-a for a in row(4, [i])) + (Q(1, 3), Q(-1, 3))
         for i in range(4)]
    for old in (True, False):
        chart = Chart(range(4), c, H, old)
        counts = [[0] * 4 for _ in range(2)]
        for selected in combinations(range(10), 5):
            x = row(10, selected)
            for integer in (False, True):
                counts[integer][chart.check(x, integer)] += 1
        assert counts[0][0] == counts[1][0] == 5
        print("fractional", "old" if old else "packed", chart.width, counts)


def test_carry():
    c, x = row(5, [1, 4]), row(5, [0, 3])
    chart = Chart((), c, (), old=True)
    bad = (2, 0, -2, 1, 1)
    assert chart.weight == [1, 2, 8, 16, 32]
    assert chart.F(bad) == 0 and bad != c
    assert chart.check(x, True) == 2
    for old, n in ((True, 48), (False, 64)):
        chart = Chart((), row(n, range(16)), (), old)
        x = row(n, list(range(14)) + [n - 2, n - 1])
        assert chart.width == 64 and chart.check(x, True) == 2
    print("carry and width 64 OK")


def test_repeated():
    c = row(16, range(7))
    H = []
    for i in range(3):
        support = set(range(7)) - {0, 1 + 2 * i, 2 + 2 * i}
        support.update(range(7 + 3 * i, 10 + 3 * i))
        H.append(sub(row(16, support), c))
    x = row(16, [7, 9, 10, 12, 13, 14, 15])
    for flip in (False, True):
        if flip:
            c = tuple(1 - v - sum(t) for v, t in zip(c, zip(*H)))
            x = tuple(1 - a for a in x)
        chart = Chart((7, 10, 13), c, H)
        assert chart.check(x, False) == 3
        assert chart.check(x, True) == 2
        a, b = chart.solve(x, True)
        assert (b if flip else a) == (0, 0)
        assert (a if flip else b) == (8, 11)
    print("repeated indices and complement OK")


def test_grid():
    def make(spec):
        return row(25, (5 * i + int(j) for i, s in enumerate(spec.split("/")) for j in s))
    x, y, a, b = map(make, ("012/03/04/1/2", "123/01/04/0/2",
                          "124/03/02/1/0", "124/01/02/3/0"))
    for v in (x, y, a, b):
        margins = [3, 2, 2, 1, 1]
        assert [sum(v[5*i:5*i+5]) for i in range(5)] == margins
        assert [sum(v[j::5]) for j in range(5)] == margins
    assert x[0] and all(not v[0] for v in (y, a, b))
    assert not any(x[5*i+j] and not x[j] and not x[5*i]
                   for i in range(1, 5) for j in range(1, 5))
    for pad in (0, 7):
        chart = Chart((3, 8), b + (1,) * pad,
                      [sub(t, b) + (0,) * pad for t in (y, a)])
        xx = x + (1,) * pad
        assert chart.check(xx, False) == 3
        assert chart.check(xx, True) == 2
        assert chart.proxy((1, 1))[18] == -1
        assert sum(max(t, 0) for t in sub(x, y)) == 3
    count = 0
    for rows in product(tuple(combinations(range(4), 2)), repeat=4):
        if any(sum(b in r for r in rows) != 2 for b in range(4)):
            continue
        count += 1
        for a, r in enumerate(rows):
            for b in r:
                assert any(b not in s and set(s) - set(r) for s in rows)
    assert count == 90
    print("grid, regular matrices", count)


def test_quotas():
    for g, w, t in ((8, 4, (2,) * 8), (8, 5, (2,) * 8),
                    (6, 6, (2, 2, 3, 3, 3, 3))):
        n = g * w
        omitted = tuple(range(0, n, w))
        J = tuple(j for j in range(n) if j % w)
        c = tuple(t[i // w] if i % w == 0 else 0 for i in range(n))
        H = [sub(row(n, [j]), row(n, [j // w * w])) for j in J]
        chart = Chart(J, c, H)
        assert chart.width == g * w.bit_length()
        entries = {}
        for r in (1, 2):
            pairs = list(combinations_with_replacement(range(g), r))
            for a, b in product(pairs, repeat=2):
                if set(a) & set(b):
                    continue
                h = tuple(a.count(i) - b.count(i) for i in range(g))
                positions = [i * w + j for i in range(g) for j in range(t[i] + h[i])]
                x = row(n, positions)
                f = chart.F(x)
                assert f and f not in entries
                entries[f] = (a, b)
                d = chart.decode(x)
                assert tuple(d[i] for i in omitted) == h
                assert sum(max(0, v) for v in d) == r
        assert len(entries) == (868 if g == 8 else 270)
        print("quota", g, w, "width", chart.width, "nonzero keys", len(entries))


def test_stream():
    n = 40
    pairs = sorted(combinations_with_replacement(range(n), 2), key=lambda p: (p[1], p[0]))
    def rank(i, j):
        return j * (j + 1) // 2 + i
    assert all(rank(*p) == i for i, p in enumerate(pairs))
    assert len(pairs) <= 1024
    src = [(i, (0, 0), (1, 39)) for i in (0, 4096, 8193, 73730, 131100)]
    cursor, codes = 0, []
    for i, a, b in src:
        while i - cursor >= 4096:
            codes.append(4095)
            cursor += 4096
        codes.append((i - cursor) | (rank(*a) << 12) | (rank(*b) << 22))
        cursor = i + 1
    cursor, dst = 0, []
    for code in codes:
        assert 0 <= code < 1 << 32
        cursor += (code & 4095) + 1
        a, b = pairs[(code >> 12) & 1023], pairs[code >> 22]
        if a != b:
            dst.append((cursor - 1, a, b))
    assert dst == src
    print("packed stream", len(src), "patches", len(codes), "words")


if __name__ == "__main__":
    test_fractional()
    test_carry()
    test_repeated()
    test_grid()
    test_quotas()
    test_stream()
    print("OK")
