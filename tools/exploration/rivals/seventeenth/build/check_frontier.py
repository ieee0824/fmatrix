"""Check FRONTIER.md against direct votes for every binary column up to 9 rows."""

from itertools import product


def ceildiv(x, y):
    return (x + y - 1) // y


def direct(x, u, r):
    # Counts of actual rows only, including the last incomplete line.
    groups = [[0, 0] for _ in range(r)]
    for t, bit in enumerate(x):
        groups[t // u % r][bit] += 1
    errors = sum(min(z, o) for z, o in groups)
    ones = sum(o > z for z, o in groups)
    zeros = sum(o < z for z, o in groups)
    return min(ones, 1 + zeros), errors


def cover(m, v, t):
    h = ceildiv(m, v)
    p = m - (h - 1) * v
    if t <= h * p:
        return ceildiv(t, h)
    return p + ceildiv(t - h * p, h - 1)


def alternating(x):
    hits, one, two = 0, 1, 0
    for a, b in zip(x, x[1:]):
        d = a ^ b
        hits += d & two
        one, two = 1 & ~(d & (one | two)), d & one
    return hits


def width_price(m, s, b, d, c, v):
    missing = max(0, d - v)
    return ceildiv(c * missing * (m + v - 1) + v * (b * s - missing),
                   b * (m + v - 1))


def partial_blocks(x, u):
    n = ceildiv(len(x), u)
    votes = [sum(2 * bit - 1 for bit in x[t:t + u]) for t in range(0, len(x), u)]
    floor = (len(x) - sum(map(abs, votes))) // 2
    choices = [direct(x, u, r) for r in range(2, n + 1)]
    for delta in range(1, u + 1):
        labels = tuple(None if abs(v) < delta else int(v > 0) for v in votes)
        s = min(labels.count(0), labels.count(1))
        for b in range(1, n + 1):
            d = len({labels[t:t + b] for t in range(n - b + 1)
                     if None not in labels[t:t + b]})
            for c in (3, 11):
                price = c * floor + min(ceildiv(c * delta * d, b),
                                        ceildiv(s * d, n + d - 1))
                assert all(price <= w + c * e for w, e in choices)


def check_column(x, relaxed):
    m, w = len(x), sum(x)
    s, raw = min(w, m - w), min(w, 1 + m - w)
    widths = range(2, m)
    first = {v: direct(x, 1, v) for v in widths}
    upper = {v: [direct(x, u, r) for u in range(v, m, v)
                 for r in range(2, ceildiv(m, u) + 1)] for v in widths}
    a = alternating(x)
    bits = sum(bit << j for j, bit in enumerate(x))
    assert a == min((bits ^ y).bit_count() for y in relaxed)
    bcost = {v: min(cover(m, v, w), 1 + cover(m, v, m - w)) for v in widths}
    assert list(bcost.values()) == sorted(bcost.values())
    for v in widths:
        partial_blocks(x, v)
        literals, e = first[v]
        assert literals + e >= bcost[v]
        assert all(ue >= a for _, ue in upper[v])
        if 2 * v >= m:
            p = m - v
            f = sum(x[p:v])
            mismatch = sum(i != j for i, j in zip(x[:p], x[v:]))
            assert e == mismatch and len(upper[v]) == 1
            lo = abs(sum(x[:p]) - sum(x[v:]))
            assert 0 <= lo <= mismatch and (mismatch - lo) % 2 == 0
            paired = min(ceildiv(w, 2), 1 + ceildiv(m - w, 2))
            assert max(raw - p, paired) == bcost[v]
            for c in (3, 11):
                assert 2 * (literals + c * e) == (
                    min(w + f, 2 + 2 * v - w - f) + (2 * c - 1) * mismatch)
                suffix = max(raw - p, min(paired, c * a + (w > a)))
                assert suffix >= min(bcost[v], c * a + (w > a))
                assert suffix <= min(t + c * h for t, h in [first[v]] + upper[v])

    for b in range(1, m + 1):
        d = len({x[t:t + b] for t in range(m - b + 1)})
        mb = (2 << (b // 2)) + (2 << ((b - 1) // 2)) - 2
        for v in widths:
            # Any position with period v, and any coarser digit beyond v.
            assert d <= v + b * first[v][1]
            group_sizes = [len(range(j, b - 1, v)) for j in range(v)]
            mv = 2 + 2 * sum((1 << h) - 1 for h in group_sizes)
            assert mv <= mb
            assert all(d <= mv + b * ue for _, ue in upper[v])
        for c in (3, 11):
            bound = min(ceildiv(c * d, b), ceildiv(s * d, m + d - 1))
            f = {v: width_price(m, s, b, d, c, v) for v in widths}
            assert bound <= min(f.values())
            for v in widths:
                literals, e = first[v]
                assert f[v] <= literals + c * e
                assert bcost[v] + (c - 1) * ceildiv(max(0, d - v), b) <= literals + c * e
                level = max(a, ceildiv(max(0, d - mb), b))
                assert (c * level + (w > level), level) <= min(
                    (t + c * ue, ue) for t, ue in upper[v])
            for lo in widths:
                best = f[lo]
                for hi in range(lo, m):
                    best = min(best, f[hi])
                    assert best == min(f[lo], f[hi], f[max(lo, min(d, hi))])


def check():
    count = 0
    for m in range(3, 10):
        relaxed = []
        for y in range(1 << m):
            changes = (y ^ (y >> 1)) & ((1 << (m - 1)) - 1)
            if not changes & (changes >> 1):
                relaxed.append(y)
        for x in product((0, 1), repeat=m):
            check_column(x, relaxed)
            count += 1
    print("PASS frontier", count)


if __name__ == "__main__":
    check()
