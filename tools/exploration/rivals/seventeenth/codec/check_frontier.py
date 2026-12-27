"""Independent finite checks of the bounds in FRONTIER.md."""

from collections import defaultdict
from itertools import product
from math import isqrt, prod

from check_ragged import ceildiv, full, paths, short, splits, vote


def crossing(m, u, v):
    if not u * u < m <= v * v:
        return 0
    if u == 1:
        assert v < m
        return v
    return u if v >= m or m <= u * (v + 1) else v


def scan(m, stage_limit, first_two=False):
    """Only the global width and structural bounds, no input-column pruning."""
    q_min = isqrt(4 * m - 1) + 1

    def visit(u, paid, q, seq):
        if u >= m:
            yield seq, q
            return
        max_width = m - 1 if u == 1 else ceildiv(m, u)
        if first_two and u == 1:
            max_width = 2
        for r in range(2, max_width + 1):
            v = u * r
            new = paid + r + 2
            rem = ((m**3 - 1) // v**3).bit_length()
            if new + rem > stage_limit:
                if r >= 4:
                    break
                continue
            cut = q or crossing(m, u, v)
            if cut:
                extra = 8 * (cut + ceildiv(m, cut) - q_min)
                if new + rem + extra > stage_limit:
                    continue
            yield from visit(v, new, cut, seq + (r,))

    yield from visit(1, 0, 0, ())


def check_shapes():
    # Only integer comparisons in the proof of sum g_r < 1.
    numerators = (106, 228, 250, 190, 114, 59, 27)
    for r, price in enumerate(numerators, start=2):
        assert r**23 * 1000**4 <= price**4 * 2**(9*r + 18)
    assert 9**23 * 100**4 < 8**23 * 2**9 * 42**4
    assert sum(numerators[:-1]) * 58 + numerators[-1] * 100 < 58000
    for r, price in enumerate((298, 147, 89, 60), start=2):
        assert 1000**4 < price**4 * r**7
    total = 0
    for m in range(3, 41):
        base = isqrt(4 * m - 1) + 1
        lo = (m**3 - 1).bit_length()
        all_scores = {}
        for seq in paths(m):
            _, q, a = min(splits(m, seq), key=lambda s: (s[1] + s[2], s[1]))
            u, hits = 1, []
            for r in seq:
                v = u * r
                cut = crossing(m, u, v)
                if cut:
                    hits.append(cut)
                u = v
            assert hits == [q]
            stage = sum(r + 2 for r in seq)
            assert stage >= lo and q + a >= base
            all_scores[seq, q] = stage + 8 * (q + a - base)
            total += 1
        for bound in sorted({lo, lo + 1, lo + 2, *all_scores.values()}):
            want = {key for key, cost in all_scores.items() if cost <= bound}
            got = list(scan(m, bound))
            assert len(got) == len(want) and set(got) == want
    winners = list(scan(65535, 50, first_two=True))
    assert len(winners) == 7 and all(q == 256 and prod(seq) == 65536
                                     for seq, q in winners)
    return total, len(winners)


def check_gap():
    """All nonconstant low periods and high aligned strings at a crossing."""
    for m in range(3, 41):
        for u in range(2, isqrt(m - 1) + 1):
            low = [sum(((z >> (i % u)) & 1) << i for i in range(m))
                   for z in range(1, (1 << u) - 1)]
            for v in range(2*u, m, u):
                if v*v < m:
                    continue
                a = ceildiv(m, v)
                high = [sum(((z >> (i // v)) & 1) << i for i in range(m))
                        for z in range(1, (1 << a) - 1)]
                t, delta = divmod(m - (a-1)*v, u)
                gap = m // u + t*(u-2) + max(0, delta-1)
                assert min((x ^ y).bit_count() for x in low for y in high) == gap


def relax(x, u, r, c):
    """Histogram bound. Return both endpoint search and exhaustive relaxation."""
    m = len(x)
    n, h = divmod(m // u, r)
    delta = m % u
    r0 = r - int(bool(delta))
    arr = sorted(u - 2 * sum(x[i:i+u]) for i in range(0, m - delta, u))
    d, lower, upper = [0], sum(t < 0 for t in arr), sum(t <= 0 for t in arr)
    for change in arr:
        d.append(d[-1] + change)
    quick, all_choices = [], []
    for chi in range(1 + int(bool(delta))):
        bias = n * chi
        limit = n * r0 + h
        left = min(limit, max(0, lower - bias))
        right = min(limit, max(0, upper - bias))
        y1 = (ceildiv(left, n + 1) if left <= (n + 1) * h
              else ceildiv(left - h, n))
        y2 = (right // n if n and right <= n * (r0 - h)
              else (right + r0 - h) // (n + 1))
        assert 0 <= y1 <= r0 and 0 <= y2 <= r0
        for y in range(r0 + 1):
            low = bias + n * y + max(0, y - r0 + h)
            high = bias + n * y + min(y, h)
            e0 = sum(x) + chi * (delta - 2 * sum(x[m-delta:]))
            w = min(y + chi, 1 + r - y - chi)
            def bill(z):
                err = e0 + d[z]
                return w + c * err, err
            all_choices.extend(bill(z) for z in range(low, high + 1))
            if y in (y1, y2):
                quick.append(bill(min(high, max(low, lower))))
    return min(quick), min(all_choices)


def weighted(x, u, r, c):
    """Undo majority compression only on mixed and last partial blocks."""
    blocks = [x[i:i+u] for i in range(0, len(x), u)]
    key = [int(2 * sum(block) > len(block)) for block in blocks]
    ones = [u * sum(key[j::r]) for j in range(r)]
    size = [u * len(key[j::r]) for j in range(r)]
    for i, block in enumerate(blocks):
        if len(block) < u or (0 < sum(block) < u):
            ones[i % r] += sum(block) - u * key[i]
            size[i % r] += len(block) - u
    pos = sum(2 * h > n for h, n in zip(ones, size))
    neg = sum(2 * h < n for h, n in zip(ones, size))
    errors = sum(min(h, n - h) for h, n in zip(ones, size))
    return min(pos, 1 + neg) + c * errors, errors


def check_votes():
    cases = 0
    for m in range(3, 9):
        for x in product((0, 1), repeat=m):
            for u in range(1, m):
                last = m - 1 if u == 1 else ceildiv(m, u)
                for r in range(2, last + 1):
                    for c in (3, 11):
                        quick, brute = relax(x, u, r, c)
                        exact = vote(x, u, r, c)[:2]
                        assert quick == brute and quick <= exact
                        assert weighted(x, u, r, c) == exact
                        cases += 1
    return cases


def combine(left, right, middle):
    """Assign just the columns in which both sides might improve on middle."""
    k = len(middle)
    owners = []
    for j, cap in enumerate(middle):
        a = any(row[j] < cap for _, row in left)
        b = any(row[j] < cap for _, row in right)
        owners.append((0, 1) if a and b else (int(b),))

    def score(rows, take):
        return min((stage + sum(min(row[j], middle[j])[0] for j in take),
                    sum(min(row[j], middle[j])[1] for j in take))
                   for stage, row in rows)

    split = []
    for assign in product(*owners):
        x = score(left, [j for j in range(k) if not assign[j]])
        y = score(right, [j for j in range(k) if assign[j]])
        split.append((x[0] + y[0], x[1] + y[1]))
    direct = []
    for i, a in left:
        for j, b in right:
            prices = [min(h, u, v) for h, u, v in zip(middle, a, b)]
            direct.append((i + j + sum(w for w, _ in prices),
                           sum(e for _, e in prices)))
    assert min(split) == min(direct)


def check_join():
    count = 0
    for m in (13, 24, 39, 64, 81):
        cols = [[int(i % 3 == 0), (i // 2) % 2, int(i == m - 1),
                 (i // 9) % 2, (i // 5) % 2 ^ (i % 2)] for i in range(m)]
        for c in (3, 11):
            sets = defaultdict(lambda: [set(), set()])
            costs = {}
            for seq in paths(m):
                u = 1
                for j, r in enumerate(seq):
                    v = u * r
                    if (u, r) not in costs:
                        costs[u, r] = tuple(vote(z, u, r, c)[:2] for z in zip(*cols))
                    if crossing(m, u, v):
                        lset, rset = sets[u, r]
                        lset.add(seq[:j])
                        rset.add(seq[j+1:])
                    u = v

            def profile(start, seq):
                current = [(10**9, 0)] * len(cols[0])
                for r in seq:
                    current = list(map(min, current, costs[start, r]))
                    start *= r
                return sum(2 + r for r in seq), current

            for (u, r), (ls, rs) in sets.items():
                left = [profile(1, seq) for seq in ls]
                right = [profile(u * r, seq) for seq in rs]
                assert min(t for t, _ in left) == full(u)
                assert min(t for t, _ in right) == short(ceildiv(m, u * r))
                combine(left, right, costs[u, r])
                count += 1
    return count


if __name__ == "__main__":
    check_gap()
    print("shapes, parity optima", check_shapes())
    print("vote cases", check_votes())
    print("frontier joins", check_join())
