#!/usr/bin/env python3
"""Eight vertices in a seven-dimensional binary set of size >= 38.

The first seven axes span an affine space of dimension seven and the
eighth coordinate is affine with slopes in {-1,0,1}. We check the cofactor bounds for a simplex of eight
vertices and up to two additional (arbitrary ternary) edge directions.
No device access or dependencies outside the standard library.
"""
from collections import Counter
from functools import cache
from itertools import combinations, combinations_with_replacement, permutations

IDS = range(16)
X = tuple(tuple((v >> j) & 1 for j in range(4)) for v in IDS)
# Primitive normals of the four kinds of 3-flat that can contain >= 5
# of 16 binary points, up to complementing and permuting coordinates.
NORMAL = ((0, 0, 0, 1), (0, 0, -1, 1), (0, 1, -1, -1), (-1, 1, 1, -1))


def require(ok, why):
    if not ok:
        raise ValueError(why)


def dot(a, b):
    return sum(x*y for x, y in zip(a, b, strict=True))


@cache
def det(rows):
    if not rows:
        return 1
    return sum(v*(-1)**j*det(tuple(r[:j]+r[j+1:] for r in rows[1:]))
               for j, v in enumerate(rows[0]) if v)


def cofactor(rows, i, j):
    return (-1)**(i+j)*det(tuple(r[:j]+r[j+1:] for k, r in enumerate(rows) if k != i))


@cache
def bound(a):
    # a holds seven nonnegative coefficients, sorted largest first.
    # Set the eighth to zero. On the +/-1 cube split the axes by
    # disagreement of the two extra edges (negate one so n <= 4).
    # Positions in the smaller set get multiplier 2*(8-n).
    t = sum(a)
    return 2*max(n*t+(8-2*n)*sum(a[:n]) for n in range(1, 5))


def safe(row):
    a = tuple(map(abs, row))
    return sum(a) <= 9 or bound(tuple(sorted(a, reverse=True))) <= 128


def image(points, transform):
    return tuple(sorted(transform[x] for x in points))


def mask(points):
    return sum(1 << x for x in points)


def representatives():
    # Compute all affine 3-flats by the four signed minors of a facet
    # together with its constant coefficient. Also check full 4-flats:
    # use five independent points in the same bin, and one point in
    # each of its three neighboring bins.
    flats = set()
    worst = max_det = 0
    for pts in combinations(IDS, 4):
        rows = tuple((1,)+X[x] for x in pts)
        # Adding a first row and expanding in it yields f=(c,gradient).
        f = tuple((-1)**j*det(tuple(r[:j]+r[j+1:] for r in rows)) for j in range(5))
        if not any(f):
            continue
        vals = tuple(dot(f, (1,)+v) for v in X)
        flat = tuple(x for x in IDS if vals[x] == 0)
        if len(flat) >= 5:
            flats.add(flat)
        m = max(map(abs, vals))
        max_det = max(max_det, m)
        # If the three neighbor points have tails a,b,c, the row is
        # (-f(a),-f(b),-f(c),grad f). Use the maximum at all three.
        row = (m,)*3 + tuple(map(abs, f[1:]))
        worst = max(worst, bound(tuple(sorted(row, reverse=True))))
    require((len(flats), max_det, worst) == (60, 3, 120), "full bin")
    print("4-flat determinants", max_det, "cross bound", worst)

    transforms = []
    for p in permutations(range(4)):
        z = tuple(sum(v[k] << i for i, k in enumerate(p)) for v in X)
        transforms.extend(tuple(x ^ flip for x in z) for flip in IDS)
    found, reps = set(), []
    for normal in NORMAL:
        flat = tuple(x for x in IDS if not dot(normal, X[x]))
        orbit = {image(flat, t) for t in transforms}
        require(not found.intersection(orbit), "duplicate orbit")
        found.update(orbit)
        stabilizer = [t for t in transforms if image(flat, t) == flat]
        for m in range(5, len(flat)+1):
            for subset in combinations(flat, m):
                key = mask(subset)
                if all(mask(t[x] for x in subset) >= key for t in stabilizer):
                    reps.append((normal, subset))
    require(found == flats, "missing or extra affine flat")
    counts = Counter(f for f, _ in reps)
    require([counts[f] for f in NORMAL] == [8, 12, 2, 2], "flat subsets")
    return reps


def bases(normal, subset):
    # Choose four points of the largest bin. Project away a pivot of
    # the primitive normal. Only unimodular choices are needed.
    pivot = next(j for j, x in enumerate(normal) if x)
    for pts in combinations(subset, 4):
        rows = tuple((1,)+X[x][:pivot]+X[x][pivot+1:] for x in pts)
        d = det(rows)
        if abs(d) != 1:
            continue
        forms = []
        for i in range(4):
            h = tuple(d*cofactor(rows, i, j) for j in range(4))
            grad = h[1:1+pivot]+(0,)+h[1+pivot:]
            vals = tuple(h[0]+dot(grad, v) for v in X)
            require(all(vals[q] == int(j == i) for j, q in enumerate(pts)), "barycentric")
            forms.append((vals, grad))
        yield tuple(forms)


def check_flat(normal, subset):
    # First three axes exhibit all eight patterns. Complement those
    # axes so that 000 indexes a largest bin, whose tails are subset.
    # A 3-flat has at most 8 vertices and at least 5 are present.
    vals = tuple(dot(normal, v) for v in X)
    choices = tuple(bases(normal, subset))
    require(choices, "no unit simplex")
    limit = len(subset)

    @cache
    def test(a, b, c, x, n):
        # One representative from each of the three adjacent bins.
        # x lies in a bin whose set bits select the first n of these.
        # Return 0 if coplanar, 1 if safely spanned, 2 if unresolved.
        u, v, w = vals[a], vals[b], vals[c]
        delta = vals[x]-u-(v if n >= 2 else 0)-(w if n == 3 else 0)
        if not delta:
            return 0
        require(abs(delta) <= 8, "outside edge coefficient")
        f = (-u, -v, -w)+normal
        if not safe(f):
            return 2
        for j in range(n):
            if not safe(f[:j]+(f[j]-delta,)+f[j+1:]):
                return 2
        # For j>=n the neighbor row is just delta*e_j (<=8).
        for forms in choices:
            for h, grad in forms:
                tau = h[x]-h[a]-(h[b] if n >= 2 else 0)-(h[c] if n == 3 else 0)
                z = (-h[a], -h[b], -h[c])+grad
                if not safe(tuple(delta*q-tau*p for q, p in zip(z, f))):
                    break
            else:
                return 1
        return 2

    def score(t, i, x):
        # Symmetric under permutations of the three bin axes.
        a, b, c = t
        if i == 1:
            return test(a, b, c, x, 1)
        if i == 2:
            return test(b, a, c, x, 1)
        if i == 4:
            return test(c, a, b, x, 1)
        if i == 3:
            return test(a, b, c, x, 2)
        if i == 5:
            return test(a, c, b, x, 2)
        if i == 6:
            return test(b, c, a, x, 2)
        return test(a, b, c, x, 3)

    survivors = maximum = 0
    for t in combinations_with_replacement(IDS, 3):
        bins = [subset]
        unresolved = []
        for i in range(1, 8):
            candidates = []
            for x in IDS:
                result = score(t, i, x)
                if result != 1:
                    candidates.append(x)
                if result == 2:
                    unresolved.append((i, x))
            bins.append(candidates)
            if not candidates:
                break
        if len(bins) != 8 or not all(bins):
            continue
        total = sum(min(limit, len(b)) for b in bins)
        if total < 38:
            continue
        # Rank seven needs an actual point outside the current 6-flat.
        # Keeping this point, replace just one of the three neighboring
        # representatives. Any point admitting a good basis is absent.
        for i, x in unresolved:
            survivors += 1
            count = total
            for j in range(3):
                group = bins[1 << j]
                remaining = sum(score(t[:j]+(q,)+t[j+1:], i, x) != 1 for q in group)
                count += min(limit, remaining)-min(limit, len(group))
            maximum = max(maximum, count)
            require(count < 38, (normal, subset, t, i, x, count))
    test.cache_clear()
    return survivors, maximum


def main():
    reps = representatives()
    outcomes = {}
    for normal, subset in reps:
        count, maximum = check_flat(normal, subset)
        if count:
            outcomes[subset] = (count, maximum)
    require(outcomes == {(0, 1, 2, 13, 14): (140, 35),
                         (0, 1, 6, 7, 10): (16, 30),
                         (0, 3, 5, 10, 12): (60, 31)}, "surviving cases")
    print("3-flat subsets", len(reps), "unresolved before neighbor replacement", outcomes)


if __name__ == "__main__":
    main()
