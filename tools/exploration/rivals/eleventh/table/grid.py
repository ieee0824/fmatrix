"""Cross coordinates, packed checks and shortest integer grid corrections."""
from itertools import combinations, permutations, product
from collections import Counter
from check import M, Chart, row, sub, dot, lanes


def plus(a, b):
    return tuple(u + v for u, v in zip(a, b))


def disguised_columns(p, q):
    # Independent row equations and all but one column equation, then
    # an invertible triangular transformation. The physical order is shuffled.
    cells = [(i, j) for i in range(p) for j in range(q)]
    cells = cells[1::2][::-1] + cells[0::2]
    G = []
    for i, j in cells:
        v = row(p, [i]) + row(q-1, [j])
        G.append(tuple(3 * x - (v[k-1] if k else 0) for k, x in enumerate(v)))
    return G, cells


def discover(G, o):
    # Input rank r = len(G[0]) is known from the old chart.
    n = len(G)
    columns = range(n)
    assert len(set(G)) == n
    targets = {plus(G[o], G[j]): j for j in columns if j != o}
    diagonal = {}
    for a, b in combinations((j for j in columns if j != o), 2):
        j = targets.get(plus(G[a], G[b]))
        if j is not None:
            assert j not in diagonal
            diagonal[j] = a, b
    star = set(columns) - set(diagonal)
    assert o in star and len(star) == len(G[0])
    assert all({a, b} <= star for a, b in diagonal.values())
    # For a complete rectangle, the neighbors of any arm are the opposite arm.
    first = min(star - {o})
    right = {b if a == first else a for a, b in diagonal.values() if first in (a, b)}
    left = star - right - {o}
    assert left and right
    labels = {(o, o): o}
    labels.update({(a, o): a for a in left})
    labels.update({(o, b): b for b in right})
    for j, (a, b) in diagonal.items():
        if a in right:
            a, b = b, a
        assert a in left and b in right and (a, b) not in labels
        labels[a, b] = j
    assert len(labels) == n == (len(left)+1) * (len(right)+1)
    return (o,) + tuple(sorted(left)), (o,) + tuple(sorted(right)), labels


def setup(p, q, support, root=0):
    G, cells = disguised_columns(p, q)
    R, C, labels = discover(G, root)
    anchor = tuple(int(v in support) for v in cells)
    n = p*q
    J = tuple(labels[a, b] for a in R[1:] for b in C[1:])
    o = root
    H = []
    for a in R[1:]:
        for b in C[1:]:
            h = sub(row(n, [labels[a, b], o]), row(n, [a, b]))
            H.append(h)
            assert not any(sum(t * u for t, u in zip(h, eq)) for eq in zip(*G))
    c = tuple(x - sum(anchor[j] * y for j, y in zip(J, coeff))
              for x, coeff in zip(anchor, zip(*H)))
    chart = Chart(J, c, H)
    assert chart.proxy([anchor[j] for j in J]) == anchor
    # Drop the root field. Row weight supplies it. Pack mask below the check.
    shift = 0
    weights = [0] * n
    shifts = {}
    base = 0
    for arm, opposite in ((R[1:], len(C)), (C[1:], len(R))):
        for i in arm:
            shifts[i] = shift, (1 << opposite.bit_length()) - 1
            base += c[i] << shift
            weights[i] = 1 << shift
            shift += opposite.bit_length()
    assert shift <= 32
    for j, (a, b) in enumerate(product(R[1:], C[1:])):
        weights[labels[a, b]] = weights[a] + weights[b]
    weights = [v << 32 for v in weights]
    for i, j in enumerate(J):
        weights[j] |= 1 << i
    return chart, anchor, R, C, labels, weights, shifts, base, shift


def packed(info, x):
    chart, ref, R, C, labels, weights, shifts, base, width = info
    assert sum(x) == sum(ref)
    packed = (-(base << 32) + sum(u for u, v in zip(weights, x) if v)) % M
    mask = packed & 0xffffffff
    assert mask == sum(x[j] << i for i, j in enumerate(chart.J))
    counts = ((packed >> 32) + base) & 0xffffffff
    h = [0] * len(x)
    for i, (s, field) in shifts.items():
        h[i] = ((counts >> s) & field) - chart.c[i]
    h[R[0]] = -sum(h)
    assert tuple(h) == sub(x, chart.proxy([x[j] for j in chart.J]))
    assert (packed >> 32 == 0) == (not any(h))
    # Margin defects on the root row/column are not h[root] alone.
    def defects(ids):
        v = {k: h[k] for k in ids[1:]}
        v[ids[0]] = -sum(v.values())
        return v
    dr, dc = defects(R), defects(C)
    assert dr[R[0]] + dc[C[0]] == h[R[0]]
    return h, dr, dc


def labels_for(d, sign):
    return tuple(i for i, v in d.items() for _ in range(max(0, sign * v)))


def valid(pairs, sign, x, root, labels):
    seen = set()
    for a, b in pairs:
        if root in (a, b):
            continue
        j = labels[a, b]
        if j in seen or x[j] != (sign == 1):
            return False
        seen.add(j)
    return True


def overlaps(rows, cols, sign, x, root, labels):
    # Tiny exhaustive oracle for the b-matching value.
    for h in range(min(len(rows), len(cols)), -1, -1):
        for r in combinations(rows, h):
            for c in permutations(cols, h):
                if valid(tuple(zip(r, c)), sign, x, root, labels):
                    return h
    raise AssertionError("empty matching")


def try_sign(rows, cols, sign, x, root, labels, size):
    if size < max(len(rows), len(cols)):
        return None
    rows = rows + (root,) * (size - len(rows))
    cols = cols + (root,) * (size - len(cols))
    for perm in permutations(cols):
        pairs = tuple(zip(rows, perm))
        if valid(pairs, sign, x, root, labels):
            return tuple(labels[z] for z in pairs)
    return None


def verify(info, x, oracle=None, upper=None):
    chart, ref, R, C, labels = info[:5]
    h, dr, dc = packed(info, x)
    root = R[0]
    r, c = len(labels_for(dr, 1)), len(labels_for(dc, 1))
    canonical = sum(max(0, v) for v in h)
    assert canonical <= r + c
    signs = [(labels_for(dr, d), labels_for(dc, d), d) for d in (1, -1)]
    optimum = r + c - min(overlaps(a, b, d, x, root, labels) for a, b, d in signs)
    assert optimum <= canonical <= 2 * optimum
    if upper is not None:
        assert optimum <= upper and canonical <= 2*upper
    if oracle is not None:
        brute = min(sum(max(0, u-v) for u, v in zip(x, y)) for y in oracle)
        assert brute == optimum, (x, optimum, brute)
    for size in range(3):
        a, b = [try_sign(a, b, d, x, root, labels, size) for a, b, d in signs]
        assert (a is not None and b is not None) == (size >= optimum)
        if size != optimum:
            continue
        y = tuple(v - a.count(i) + b.count(i) for i, v in enumerate(x))
        assert not set(a) & set(b)
        assert all(y[j] in (0, 1) for j in chart.J)
        assert y == chart.proxy([y[j] for j in chart.J])
        right = lanes(len(x))
        assert plus(dot(y, right), dot(sub(x, y), right)) == dot(x, right)
    return optimum, canonical


def test_small():
    total = Counter()
    for p, q, points in (
        (3, 3, [(i, i) for i in range(3)]),
        (3, 3, [(0, 0), (0, 1), (1, 1), (2, 2)]),
        (3, 4, [(0, 0), (0, 1), (1, 1), (1, 3), (2, 2)]),
    ):
        for origin in (0, p*q-1):
            info = setup(p, q, set(points), origin)
            chart = info[0]
            oracle = [chart.proxy(z) for z in product((0, 1), repeat=len(chart.J))]
            for ones in combinations(range(p*q), len(points)):
                total[verify(info, row(p*q, ones), oracle)] += 1
    print("all small rows, (optimal, canonical)", sorted(total.items()))


def test_six():
    cells = {(i, (i+j) % 6) for i in range(6) for j in range(3)} - {(0, 0), (1, 1)}
    info = setup(6, 6, cells)
    chart, x = info[:2]
    assert len(chart.J) == 25 and info[-1] == 30
    yes = tuple(i for i, v in enumerate(x) if v)
    no = tuple(i for i, v in enumerate(x) if not v)
    results = Counter()
    for a, b in product(yes, no):
        y = row(36, (set(yes) - {a}) | {b})
        results[verify(info, y, upper=1)] += 1
    outside = tuple(combinations(no, 2))
    for i, pair in enumerate(combinations(yes, 2)):
        y = row(36, (set(yes) - set(pair)) | set(outside[(31*i) % len(outside)]))
        results[verify(info, y, upper=2)] += 1
    print("6x6, q=25 check=30 bits", sorted(results.items()))


def test_labels():
    for n, r in ((32, 8), (40, 8), (36, 11), (96, 18)):
        pair = [(i, 0) for i in range(n)]
        pair += [(i, j) for j in range(1, r) for i in range(1, j+1)]
        assert len(pair) == n + r*(r-1)//2 <= 256
        right = lanes(n)
        table = [plus(right[i], right[j]) for i, j in pair]
        for i, j in combinations(range(n), 2):
            assert sub(table[i], table[j]) == sub(right[i], right[j])
        for j in range(1, r):
            for i in range(1, j+1):
                code = n + j*(j-1)//2 + i-1
                assert table[code] == plus(right[i], right[j])
    print("single and double atom labels OK")


if __name__ == "__main__":
    test_small()
    test_six()
    test_labels()
    print("OK")
