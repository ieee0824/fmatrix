"""Exact certificates for five byte-affine projections of five ternary rows.

The obstruction is to arbitrary postprocessing of the five integer inner
products, even with access to the entire right vector. No timings or files.
"""
from collections import Counter
from fractions import Fraction
from itertools import product
from math import isqrt


TRITS = tuple(product((-1, 0, 1), repeat=5))


def check(cond, label):
    if not cond:
        raise AssertionError(label)


def s8(t):
    return (t + 128) % 256 - 128


def affine_obstruction():
    """Bitsets of distinct partial ternary sums, normalizing signs and order."""
    hist = Counter()

    def visit(p, left, first, sums):
        n = 5 - len(p)
        if not n:
            check(sums.bit_count() == 243, "injective")
            # Multipliers m and -m have the same test on slope magnitudes.
            allowed = tuple(m for m in range(1, 129)
                            if sum(abs(s8(m*x)) for x in p) <= 127)
            hist[allowed] += 1
            return
        last = (left - n*(n-1)//2)//n
        for x in range(first, last+1):
            more = (sums << x) | (sums << (2*x))
            if sums & more:
                continue
            # The two translated copies intersect iff sums and sums<<x do.
            visit(p+(x,), left-x, x+1, sums | more)

    visit((), 127, 1, 1)
    check(hist == {(1,): 4, (1, 3): 6, (1, 85): 6,
                   (1, 3, 9): 3, (1, 3, 85): 3, (1, 57, 85): 3},
          "canonical slope tuples")
    return sorted(hist.items())


def cyclic():
    """Seven-edge proof. Validate every one-coordinate residual bound."""
    check(2*6*7 < 128, "an admissible odd step exists")
    for m in range(256):
        a = 1 if m < 128 else 2
        for gap in (1, 2):
            for start in range(256):
                v = (start + m*gap)//256
                check(abs(3*v-a*gap) <= 2, "cyclic residual")
    bound = max(Fraction(9*(4*r)**r, 9**r) for r in range(1, 7))
    check(bound == Fraction(512, 9)**2, "cyclic volume")
    return isqrt(bound.numerator // bound.denominator)


def gaps(n, left=13, least=0):
    """Sorted n positive gaps with total excess above 1 at most 13."""
    if n == 0:
        yield ()
        return
    for excess in range(least, left//n+1):
        for suffix in gaps(n-1, left-excess, excess):
            yield (excess+1,) + suffix


def dot(a, b):
    return sum(x*y for x, y in zip(a, b, strict=True))


def row_pool(g):
    # m -> 256-m sends a row v to g-v. The component perpendicular to
    # g only changes sign. No choice matters at exact multiples of 256.
    boxes = {tuple((m*x//256, (m*x+255)//256) for x in g)
             for m in range(129)}
    out = set()
    for box in boxes:
        out.update(product(*(range(a, b+1) for a, b in box)))
    return out


def gram_limit(r):
    """Maximum of the squared determinant bound. Return an exact witness."""
    best = Fraction(0)
    witness = None
    count = pairs = 0
    for g in gaps(r):
        count += 1
        d = dot(g, g)
        if r == 1:
            if d > best:
                best, witness = Fraction(d), g
            continue
        rows = sorted(((d*dot(v, v)-dot(g, v)**2, dot(g, v), v)
                       for v in row_pool(g)), reverse=True)
        if r < 5:
            bound = Fraction(rows[0][0]**(r-1), d**(r-2))
            if bound > best:
                best, witness = bound, (g, rows[0][2])
            continue

        # The 2x2 projected Gram determinant does not exceed the
        # product of the two diagonal values. Skip only pairs incapable
        # of raising the global bound. Equality need not be revisited.
        den = d**3
        cutoff = isqrt(best.numerator*den // best.denominator)
        for i, (a, b, v) in enumerate(rows):
            if a*a <= cutoff:
                break
            for j in range(i+1, len(rows)):
                c, f, w = rows[j]
                if a*c <= cutoff:
                    break
                pairs += 1
                area = a*c - (d*dot(v, w)-b*f)**2
                if area > cutoff:
                    best = Fraction(area**2, den)
                    cutoff = area
                    witness = (g, v, w, area, d)
    return best, count, pairs, witness


def volume_check():
    expected = (196, 196, Fraction(76832, 99),
                Fraction(203297472, 39601), Fraction(69984, 5))
    for r, target in enumerate(expected, 1):
        best, count, pairs, witness = gram_limit(r)
        check(count == (14, 56, 123, 194, 254)[r-1], "gap partitions")
        check(best == target and best < 119**2, "squared volume")
        print("rank", r, "gap tuples", count, "max squared", best,
              "integer cap", isqrt(best.numerator // best.denominator))
        if r == 5:
            print("Gram pairs evaluated", pairs, "witness", witness)


def det(cols, rows):
    """Tiny integer determinants for constructive counterexamples."""
    if not rows:
        return 1
    tail = cols[1:]
    return sum((-1)**j * cols[0][r] * det(tail, rows[:j]+rows[j+1:])
               for j, r in enumerate(rows))


def total(rows, indices, weights):
    return tuple(sum(w*rows[i][j] for i, w in zip(indices, weights, strict=True))
                 for j in range(5))


def collision(code, mul, bias=(0,)*5):
    """Return two lists of TRITS indices and the same signed int8 right.

    code[i] is the byte assigned to TRITS[i]. Every projected dot must
    coincide for the two lists, while the true answers must differ.
    """
    if len(code) != 243 or len(mul) != 5 or len(bias) != 5:
        raise ValueError("expected 243 codes, 5 multipliers, 5 biases")
    f = [tuple(s8(a*q+b) for a, b in zip(mul, bias)) for q in code]
    seen = {}
    for i, p in enumerate(f):
        if p in seen:
            return (seen[p],), (i,), (1,)
        seen[p] = i

    first = next(j for j, a in enumerate(mul) if a % 2)
    inv = pow(mul[first], -1, 256)
    rest = [(j, (m*inv) % 256) for j, m in enumerate(mul) if j != first]
    order = sorted(range(243), key=lambda i: f[i][first])
    basis, pivots, edges = [], [], []
    for u, v in zip(order, order[1:]):
        delta = f[v][first]-f[u][first]
        col = (delta,) + tuple((m*delta-f[v][j]+f[u][j])//256 for j, m in rest)
        trial = basis + [col]
        pivot = next((j for j in range(5)
                      if j not in pivots and det(trial, pivots+[j])), None)
        if pivot is not None:
            basis.append(col)
            pivots.append(pivot)
            edges.append((u, v))
            continue
        weights = tuple((-1)**j * det(trial[:j]+trial[j+1:], pivots)
                        for j in range(len(trial)))
        check(max(map(abs, weights)) <= 118, "cofactors fit")
        a, b, w = zip(*((i, j, t) for (i, j), t in zip(edges+[(u, v)], weights)
                        if t))
        check(total(f, a, w) == total(f, b, w), "same observations")
        if total(TRITS, a, w) != total(TRITS, b, w):
            check(len(w) <= 6, "short certificate")
            return a, b, w
    raise AssertionError("no distinguishing edge")


def positive(a, b, w, same_histogram=False):
    """Orient each edge to make the right positive. Optionally add its reverse."""
    left, other, right = [], [], []
    for i, j, c in zip(a, b, w, strict=True):
        if c < 0:
            i, j, c = j, i, -c
        left.append(i)
        other.append(j)
        right.append(c + int(same_histogram))
        if same_histogram:
            left.append(j)
            other.append(i)
            right.append(1)
    return tuple(left), tuple(other), tuple(right)


def examples():
    code = [(256*x+121)//243 for x in range(-121, 122)]
    mul = (1, 3, 9, 27, 81)
    f = [tuple(s8(m*q) for m in mul) for q in code]
    a, b, w = (122, 131), (121, 130), (2, -1)
    check([code[i] for i in a+b] == [1, 11, 0, 9], "example codes")
    check(total(f, a, w) == total(f, b, w) == (-9, -27, -81, 13, 39), "example")
    check(total(TRITS, a, w) == (0, 0, -1, 0, 1), "first answer")
    check(total(TRITS, b, w) == (0, 0, -1, 0, 0), "second answer")
    for table, mult, bias in (
        (code, mul, (0,)*5),
        (code, (2, 4, 6, 8, 10), (0,)*5),
        (code, (3,)*5, (1,)*5),
        ([(73*i+81) % 256 for i in range(243)], (4, -6, -29, 81, 0), (1, 3, 2, -7, 0)),
        ([0]*243, mul, (0,)*5),
    ):
        cert = collision(table, mult, bias)
        ft = [tuple(s8(j*q+t) for j, t in zip(mult, bias)) for q in table]
        for same in (False, True):
            a, b, w = positive(*cert, same_histogram=same)
            check(0 < min(w) and max(w) <= 118+same, "positive weights")
            check(len(w) <= (12 if same else 6), "length")
            check(not same or Counter(a) == Counter(b), "same multiset")
            check(total(ft, a, w) == total(ft, b, w), "constructor observations")
            check(total(TRITS, a, w) != total(TRITS, b, w), "constructor answers")
    print("two-position example and five constructed certificates checked")


if __name__ == "__main__":
    print("canonical multiplier sets", affine_obstruction())
    print("cyclic integer cap", cyclic())
    volume_check()
    examples()
