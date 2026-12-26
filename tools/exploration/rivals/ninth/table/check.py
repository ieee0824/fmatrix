"""Small exact models of branch-free affine scans with exceptional row patches."""
from fractions import Fraction
from itertools import product
from random import Random

M = 1 << 16
MASK = M - 1
ZERO4 = (0, 0, 0, 0)


def signed(x):
    return ((x + 32768) & MASK) - 32768


def reduce_odd(x):
    x = Fraction(x)
    assert x.denominator & 1
    return x.numerator * pow(x.denominator, -1, M) & MASK


def plus(a, b):
    return tuple(x+y for x, y in zip(a, b))


def modadd(a, b):
    return tuple((x+y) & MASK for x, y in zip(a, b))


def dot(row, b):
    return tuple(sum(x*v[c] for x, v in zip(row, b)) for c in range(4))


def signext(a):
    return tuple(map(signed, a))


def binary(row):
    return all(x in (0, 1) for x in row)


def narrow_safe(p):
    # Signed representatives of the coefficients, not their unsigned residues.
    pos = sum(max(0, signed(x)) for x in p)
    neg = sum(max(0, -signed(x)) for x in p)
    return 128*pos+127*neg <= 32768 and 127*pos+128*neg <= 32767


class Model:
    def __init__(self, kept, c, h):
        self.j = tuple(kept)
        self.q, self.k = len(kept), len(c)
        self.d = tuple(i for i in range(self.k) if i not in kept)
        assert len(h) == self.q and len(self.d) == self.k-self.q
        assert all(len(row) == self.k for row in h)
        assert all(c[j] == 0 for j in kept)
        assert all(row[j] == int(a == t) for a, row in enumerate(h)
                   for t, j in enumerate(kept))
        self.c = tuple(map(reduce_odd, c))
        self.h = [tuple(map(reduce_odd, row)) for row in h]
        self.s = [tuple((-row[d]) & MASK for d in self.d) for row in self.h]

    def code(self, x):
        return sum(x[j] << t for t, j in enumerate(self.j))

    def predict(self, code):
        p = self.c
        for t, h in enumerate(self.h):
            if (code >> t) & 1:
                p = modadd(p, h)
        return p

    def residual(self, x):
        p = self.predict(self.code(x))
        return tuple((x[j]-p[j]) & MASK for j in self.d)

    def repair(self, x):
        """Find a nearest true binary proxy within two flips, or return None."""
        r = self.residual(x)
        best = None

        def save(cols):
            nonlocal best
            cols = tuple(sorted(cols))
            key = len(cols), cols
            if best is None or key < best:
                best = key

        def dropped_only(rem, prefix):
            cols = list(prefix)
            for d, a in zip(self.d, rem):
                if not a:
                    continue
                if a != ((2*x[d]-1) & MASK) or len(cols) == 2:
                    return
                cols.append(d)
            save(cols)

        dropped_only(r, ())
        if best and best[0] == 0:
            return ()
        dirs = {}
        signed_cols = []
        for j, s in zip(self.j, self.s):
            v = tuple(((2*x[j]-1)*a) & MASK for a in s)
            signed_cols.append((j, v))
            # Preserve a second possible position when the first is j itself.
            a = dirs.setdefault(v, [])
            if len(a) < 2:
                a.append(j)
        for j, v in signed_cols:
            rem = tuple((a-b) & MASK for a, b in zip(r, v))
            dropped_only(rem, (j,))
            for u in dirs.get(rem, ()):
                if j != u:
                    save((j, u))
        return None if best is None else best[1]

    def compile(self, x):
        cols = self.repair(x)
        if cols is not None:
            y = tuple(x[j] ^ int(j in cols) for j in range(self.k))
            z = self.code(y)
            assert self.predict(z) == y
            return z, [(j, 2*x[j]-1) for j in cols], True
        z = self.code(x)
        p = self.predict(z)
        return z, [(j, signed(x[j]-p[j])) for j in self.d if x[j] != p[j]], False

    def tables(self, b, widths):
        assert sum(widths) == self.q
        # For q=0 model the common output as the single seed.
        tables, start = [], 0
        for t, width in enumerate(widths):
            seed = dot(self.c, b) if t == len(widths)-1 else ZERO4
            table = [modadd(seed, ZERO4)]
            for h in self.h[start:start+width]:
                delta = dot(h, b)
                table += [modadd(y, delta) for y in table]
            tables.append(table)
            start += width
        return tables


def scan(codes, widths, tables):
    # No exception check, including when the final table contains the bias.
    out = []
    for z in codes:
        value = ZERO4
        for w, t in zip(widths, tables):
            value = modadd(value, t[z & ((1 << w)-1)])
            z >>= w
        out.append(signext(value))
    return out


def small(model, rng):
    rows = list(product((0, 1), repeat=model.k))
    valid = [model.predict(u) for u in range(1 << model.q) if binary(model.predict(u))]
    assert valid
    meta = []
    counts = [0]*4
    for x in rows:
        # Brute force only for these tiny test instances, independent of repair().
        distance = min(sum(a != b for a, b in zip(x, y)) for y in valid)
        z, patch, proxy = model.compile(x)
        assert proxy == (distance <= 2)
        if proxy:
            assert len(patch) == distance
        counts[min(3, distance)] += 1
        meta.append((z, patch, proxy))
    widths = [model.q] if model.q < 2 else [model.q//2, model.q-model.q//2]
    inputs = [[(-128, 127, -1, 1)]*model.k,
              [tuple(rng.randrange(-128, 128) for _ in range(4)) for _ in range(model.k)],
              [tuple((-128, 127)[(i+j) & 1] for j in range(4)) for i in range(model.k)]]
    for b in inputs:
        tables = model.tables(b, widths)
        normal = scan([z for z, _, _ in meta], widths, tables)
        for x, (z, patch, proxy), base in zip(rows, meta, normal):
            want = dot(x, b)
            result = base
            for j, scale in patch:
                result = plus(result, tuple(scale*v for v in b[j]))
                if proxy:
                    assert all(-32768 <= y <= 32512 for y in result)
            assert (result if proxy else signext(result)) == want
            # Test the general integer-lift criterion separately on the original code.
            p = model.predict(model.code(x))
            if narrow_safe(p):
                t = tuple(map(signed, p))
                a = dot(t, b)
                assert a == signext(a)
                assert plus(a, dot(tuple(u-v for u, v in zip(x, t)), b)) == want
    return counts


def two_inputs(k):
    # The remaining k-2 coordinates all predict z0+z1.
    return Model([0, 1], [0]*k, [[1, 0]+[1]*(k-2), [0, 1]+[1]*(k-2)])


def overflow():
    model = two_inputs(256)
    x = (1,)*256
    b = [(-128, 127, -127, 126)]*256
    t = model.tables(b, [1, 1])
    base = scan([model.code(x)], [1, 1], t)[0]
    delta = dot((0, 0)+(-1,)*254, b)
    want = dot(x, b)
    assert (base[0], delta[0], want[0]) == (256, 32512, -32768)
    assert plus(base, delta) != want
    assert signext(plus(base, delta)) == want
    assert not narrow_safe(model.predict(model.code(x)))
    z, patch, proxy = model.compile(x)
    assert proxy and len(patch) == 1
    j, sign = patch[0]
    assert plus(scan([z], [1, 1], t)[0], tuple(sign*v for v in b[j])) == want
    assert narrow_safe([1]*256)
    assert not narrow_safe([-1]*256)  # +32768 is not a valid int16.


def table_hole():
    # Ordinary rows select one of four columns. Two exceptional rows need +B3.
    model = Model([0, 1, 2], [0, 0, 0, 1],
                  [[1, 0, 0, -1], [0, 1, 0, -1], [0, 0, 1, -1]])
    rows = [(1, 0, 0, 0), (0, 1, 0, 0), (0, 0, 1, 0), (0, 0, 0, 1),
            (1, 0, 0, 1), (1, 0, 1, 0)]
    codes = [model.code(x) for x in rows]
    b = [(-128, 1, -42, 0), (127, -64, 13, 1), (54, 8, 31, -89), (27, 80, -33, 77)]
    tables = model.tables(b, [2, 1])
    assert all(v & 3 != 3 for v in codes)
    assert all(v & 3 == 1 for v in codes[-2:])
    tables[0][3] = modadd(tables[0][1], b[3])
    codes[-2:] = [(v & ~3) | 3 for v in codes[-2:]]
    assert scan(codes, [2, 1], tables) == [dot(x, b) for x in rows]


def main():
    rng = Random(20261227)
    third = Fraction(1, 3)
    cases = [
        Model([], [1, 0, 1, 0], []),
        Model([0], [0]*6, [[1]*6]),
        two_inputs(4),
        two_inputs(7),
        Model([4, 1, 3], [0, 0, 1, 0, 0, 0],
              [[1, 0, -1, 0, 1, 0], [0, 1, -1, 0, 0, 1], [0, 0, -1, 1, 0, 0]]),
        Model(range(4), [0]*5, [[int(i == j) for j in range(4)] + [third] for i in range(4)]),
        Model([0, 1], [0, 0], [[1, 0], [0, 1]]),
    ]
    for m in cases:
        print('k', m.k, 'q', m.q, 'valid, one, two, fallback', small(m, rng))
    overflow()
    table_hole()
    print('OK: exhaustive small proxies, four-lane patches, wraparound and unused slot')


if __name__ == '__main__':
    main()
