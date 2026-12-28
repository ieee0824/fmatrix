"""Five trits per byte with five products. No timing or third-party packages.

The search admits arbitrary modular combinations and affine halving/shift
gates. The construction also checks the actual byte and word arithmetic.
"""
from collections import Counter
from itertools import combinations, product


def check(cond, label):
    if not cond:
        raise AssertionError(label)


def signed(v, modulus=256):
    return (v + modulus // 2) % modulus - modulus // 2


def word(v):
    return signed(v, 1 << 32)


def half(a, b):
    check((a + b) % 2 == 0, "half needs no rounding")
    return (a + b) // 2


def features(row):
    p = sum(x * v for x, v in zip(row, (1, 3, 9, 27, 87), strict=True))
    a = signed(-3 * p)
    b = signed(85 * p)
    h = half(p, a)
    j = half(b, h)
    c = signed(85 * j)
    f = half(j, c)
    d = signed(f + 3 * a)
    return (p, a, b, c, d), (h, j, f)


def unpack(acc, wide=False):
    p, a, b, c, d = acc
    h = half(p, a)
    j = half(b, h)
    f = half(j, c)
    if wide:
        # SQDMULH(z, +/-3 << 23) = floor(+/-3*z/256).
        # ASR(SHSUB(x,y),7) = floor((x-y)/256), including odd x-y.
        return ((p >> 8) - ((-3 * b) >> 8),
                (j >> 8) - ((-3 * c) >> 8),
                (((f - h) >> 1) >> 7) - ((3 * d) >> 8),
                (((d - f) >> 1) >> 7) - ((3 * a) >> 8),
                (a >> 8) - ((-3 * p) >> 8))
    val = (p + 3 * b, j + 3 * c, f - h - 3 * d,
           d - f - 3 * a, a + 3 * p)
    check(all(x % 256 == 0 for x in val), "low bits")
    return tuple(word(x) >> 8 for x in val)


def validate():
    codes = set()
    peaks = [0] * 8
    acc, want = [0] * 5, [0] * 5
    limit = ((1 << 31) - 1) // (127 * 128)
    overflow = None
    patterns = list(product((-1, 0, 1), repeat=5))
    for row in patterns:
        y, halves = features(row)
        codes.add(y[0])
        peaks = [max(z, abs(v)) for z, v in zip(peaks, y + halves)]
        check(unpack(y) == row, "basis")
        for b in range(-128, 128):
            vals = tuple(b * x for x in y)
            correct = tuple(b * x for x in row)
            check(unpack(vals) == unpack(vals, True) == correct, "all int8")
        for b in (-128, 127):
            for k in (1, 128, 65408, 65535, 65536, limit):
                vals = tuple(word(k * b * x) for x in y)
                correct = tuple(k * b * x for x in row)
                check(unpack(vals, True) == correct, "wide endpoint")
                in_range = all(-(1 << 23) <= x < (1 << 23) for x in correct)
                check((unpack(vals) == correct) == in_range, "word endpoint")
            values = tuple(word((limit + 1) * b * x) for x in y)
            if row == (-1,) * 5 and b == -128:
                overflow = unpack(values, True)[0]
        b = (len(codes) * 53 % 256) - 128
        for i in range(5):
            acc[i] += y[i] * b
            want[i] += row[i] * b
    check(unpack(acc) == unpack(acc, True) == tuple(want), "mixed signs")
    check(len(codes) == 243 and peaks == [127, 125, 127, 110, 123, 81, 74, 66], "ranges")
    check(overflow == 132224 and limit == 132104, "longer counterexample")
    print("codes", len(codes), "int8 cases", len(codes) * 256,
          "peaks P,A,B,C,D,H,J,F", peaks, "limits", 65535, limit)


def rank(vecs):
    """Integer elimination over the rationals, always at most five pivots."""
    basis = {}
    for v in vecs:
        for i in range(len(v)):
            if v[i] == 0:
                continue
            if i not in basis:
                basis[i] = v
                break
            p = basis[i]
            v = tuple(p[i] * x - v[i] * y for x, y in zip(v, p))
    return len(basis)


def bounded_fibers(d):
    """Nondecreasing nonnegative slopes with each value hit at most d times."""
    def walk(prefix, counts, lo, budget):
        if len(prefix) == 5:
            yield prefix
            return
        for x in range(lo, budget // (5 - len(prefix)) + 1):
            nxt = [0] * (len(counts) + 2*x)
            for i, n in enumerate(counts):
                nxt[i] += n
                nxt[i+x] += n
                nxt[i+2*x] += n
            if max(nxt) <= d:
                yield from walk(prefix + (x,), nxt, x, budget - x)
    return walk((), [1], 0, 127 // d)


def affines(group):
    return [tuple(signed(v) for v in row) for row in group
            if sum(min(v, 256-v) for v in row) <= 127]


def extend(group, slope):
    """Adjoin one vector over Z/256. Each iteration doubles the subgroup."""
    for bit in range(8):
        add = bytes((v << bit) & 255 for v in slope)
        if add in group:
            break
        group = group | {bytes((x+y) & 255 for x, y in zip(a, add)) for a in group}
    return group


def shifts(u):
    # For an affine result the residual is confined to one 2**e-wide bin.
    # The one-bit case is already represented by a half with the zero vector.
    for e in range(2, 8):
        m = 1 << e
        err = tuple(signed(x, m) for x in u)
        if sum(map(abs, err)) < m // 2:
            v = tuple((x - r) // m for x, r in zip(u, err))
            if any(v):
                yield e, v


def lower_bound():
    codes = {d: list(bounded_fibers(d)) for d in (1, 2, 4, 8)}
    fiber = {d: len(c) for d, c in codes.items()}
    check(fiber == {1: 25, 2: 0, 4: 0, 8: 0}, "first affine signal")
    print("first affine slope tuples by fiber bound", fiber)
    hist = Counter()
    special = []
    for code in codes[1]:
        initial = frozenset(bytes((m*x) & 255 for x in code) for m in range(256))
        raw = affines(initial)
        layer, seen = {initial}, {initial}
        for depth in range(3):
            later = set()
            for group in layer:
                legal = affines(group)
                hist[depth, rank(legal)] += 1
                nxt = set()
                for u in legal:
                    for e, v in shifts(u):
                        check(depth > 0, "no nonzero initial shifts")
                        if rank([u, v]) == 2:
                            # The first effective half used two independent
                            # inputs spanning raw. The next shift's input is
                            # already available. Its output adds no dimension.
                            check(depth == 2 and e == 7 and rank(raw) == 2,
                                  "exceptional shift")
                            check(rank(raw + [u]) == rank(raw + [u, v]) == 3,
                                  "dependent on required operands")
                            special.append((code, u, v))
                        nxt.add(v)
                if depth == 2:
                    continue
                for a, b in combinations(legal, 2):
                    if any((x+y) % 2 for x, y in zip(a, b)):
                        continue
                    w = tuple((x+y) // 2 for x, y in zip(a, b))
                    if depth == 0 and any(w):
                        check(rank([a, b]) == 2, "first expanding half")
                    nxt.add(w)
                for w in nxt:
                    new = extend(group, w)
                    if new not in seen:
                        later.add(new)
                        seen.add(new)
            layer = later
    check(hist == {(0, 1): 4, (0, 2): 12, (0, 3): 9,
                   (1, 2): 2, (1, 3): 37, (2, 2): 2, (2, 3): 75, (2, 4): 27},
          "reachable states")
    check(len(special) == 8, "non-collinear rounded shifts")
    print("closure counts (depth, rank)", sorted(hist.items()))
    print("non-collinear shifts at depth 2, dependent on available operands", len(special))


def prices():
    for q in range(1, 5):
        for k in (64, 96, 128, 256):
            new = (7 + 5*q) * (k//8) + 20*q
            old = (5 + 6*q) * (k//8) + 16*q
            check(new - old == (2-q) * (k//8) + 4*q, "arithmetic prices")
            if k == 128:
                print("SMMLA arithmetic, columns", 2*q, "k", k, "five", new, "six", old)


if __name__ == "__main__":
    validate()
    lower_bound()
    prices()
