#!/usr/bin/env python3
"""Check guarded Share4 costs, row screening and boundary residues, without timings."""

from collections import Counter
from random import Random


def gain(f, t):
    """Direct evaluation of the two resource tests and the weighted saving."""
    c, a = t + 5 + f, 3 * t + 5 + 5 * f
    if c > f * t or a > 3 * f * t:
        return 0
    return max(0, 13 * f * t - (7 * c + 2 * a))


def check_cost():
    changed, convex = [], []
    for t in range(1, 257):
        for f in range(1, 129):
            value, step = gain(f, t), 13 * t - 17
            old = max(0, f * step - (13 * t + 45))
            if old != value:
                changed.append((f, t))
            increment = min(max(0, step), value)
            if (f, t) == (11, 2):
                increment = 28
            assert increment == value - gain(f - 1, t)
            if t < 256 and gain(f, t - 1) + gain(f, t + 1) < 2 * value:
                convex.append((f, t))
            if t <= 3:
                left = value - gain(f, t - 1)
                right = gain(f, t + 1) - value
                assert 117 * left <= 136 * right
                if t <= 2:
                    assert 13 * left <= 9 * right
        if t >= 2:
            assert next(f for f in range(1, 129) if gain(f, t)) == need(t)
    assert changed == [(8, 2), (9, 2), (10, 2)]
    assert convex == [(8, 3), (9, 3), (10, 3)]


def need(u):
    return (11, 4, 3, 3, 3, 2)[min(7, u) - 2]


def keep(rows, limit):
    """Consecutive-pair frequencies include retained and rejected rows alike."""
    pairs = Counter()
    sequence = {}
    for mask, f in rows:
        pts = [j for j in range(mask.bit_length()) if mask >> j & 1]
        sequence[mask] = list(zip(pts, pts[1:]))
        for pair in sequence[mask]:
            pairs[pair] += f
    for mask, f in rows:
        run = 0
        for i, j in sequence[mask]:
            q, u = pairs[i, j], limit - (j - i) + 1
            if u < 2 or q < need(u):
                run = 0
                continue
            run += 1
            if q >= need(min(u, run + 1)):
                yield mask, f
                break


def costs(rows, k, limit):
    """Savings for every interval from its actual row masks, with multiplicities."""
    result = {}
    for i in range(k):
        for j in range(i + 1, min(k, i + limit) + 1):
            mask = (1 << j) - (1 << i)
            groups = Counter()
            for row, f in rows:
                groups[mask & row] += f
            result[i, j] = sum(gain(f, p.bit_count()) for p, f in groups.items() if p)
    return result


def sites(rows, k):
    """Actual run ends and the additional points before taking residues."""
    cols = [tuple(i for i, (mask, _) in enumerate(rows) if mask >> j & 1) for j in range(k)]
    edges = [0] + [x for x in range(1, k) if cols[x - 1] != cols[x]] + [k]
    extra = set()
    for a, b in zip(edges, edges[1:]):
        f = sum(rows[i][1] for i in cols[a])
        if f >= 8:
            extra.update(range(a + 1, min(b, a + 4 + (f <= 10))))
            extra.update(range(max(a + 1, b - 3), b))
    return set(edges), set(edges) | extra


def allowed(points, k, limit):
    residues = {x % limit for x in points}
    return sum(1 << (x - 1) for x in range(1, k) if x % limit in residues)


def full_grid(k):
    return (1 << (k - 1)) - 1


def optimum(values, k, limit, cuts):
    """Minimize negative saving, number of blocks and the numeric cut mask."""
    best = {0: (0, 0, 0)}
    for j in range(1, k + 1):
        if j < k and not cuts >> (j - 1) & 1:
            continue
        best[j] = min((s - values[i, j], n + 1, m | ((1 << (i - 1)) if i else 0))
                      for i, (s, n, m) in best.items() if j - i <= limit)
    return best[k]


def verify_rows(rows, k, limit, values):
    survivors = tuple(keep(rows, limit))
    if len(survivors) < len(rows):
        for edge, saved in costs(survivors, k, limit).items():
            assert values[edge] == saved, (rows, limit, edge, survivors)
    return survivors


def small():
    missed = Counter()
    matrices = partitions = conditions = 0
    for k in range(1, 7):
        choices = []
        for m in range(1 << (k - 1)):
            edges = [0] + [j for j in range(1, k) if m >> (j - 1) & 1] + [k]
            parts = list(zip(edges, edges[1:]))
            choices.append((m, parts, max(b - a for a, b in parts)))
        inputs = [((x, f),) for x in range(1, 1 << k) for f in (7, 8, 9, 10, 11)]
        weights = ((8, 1), (9, 1), (10, 1), (8, 3), (8, 8), (10, 11), (4, 4), (5, 5))
        inputs += [((x, f), (y, g)) for x in range(1, 1 << k) for y in range(x + 1, 1 << k)
                   for f, g in weights]
        for rows in inputs:
            matrices += 1
            partitions += len(choices)
            original, expanded = sites(rows, k)
            values = costs(rows, k, k)
            oracle = [None] * (k + 1)
            for m, parts, longest in choices:
                key = -sum(values[p] for p in parts), len(parts), m
                for limit in range(longest, k + 1):
                    if oracle[limit] is None or key < oracle[limit]:
                        oracle[limit] = key
            for limit in range(1, k + 1):
                conditions += 1
                best = oracle[limit]
                if best[2] & ~allowed(original, k, limit):
                    missed[k, limit] += 1
                survivors = verify_rows(rows, k, limit, values)
                grid = allowed(expanded, k, limit) if limit >= 5 else full_grid(k)
                # Containment of the unique preferred optimum suffices.
                assert best[2] & ~grid == 0
                if survivors != rows and limit >= 5:
                    grid = allowed(sites(survivors, k)[1], k, limit)
                    assert best[2] & ~grid == 0
    print("small:", matrices, "matrices,", partitions, "partitions,", conditions, "widths")
    print("original grid missed:", dict(missed))
    assert conditions == 119361 and missed == {(6, 4): 13}


def witness():
    for limit in (4, 256):
        k = limit + 2
        for f in (8, 9, 10):
            rows = (((1 << k) - 1, f),)
            values = costs(rows, k, limit)
            original, expanded = sites(rows, k)
            old = optimum(values, k, limit, allowed(original, k, limit))
            best = optimum(values, k, limit, full_grid(k))
            direct = 13 * k * f
            assert old[1:] == (2, 2) and best[1:] == (2, 4)
            assert old[0] - best[0] == 9 * f - 71
            assert optimum(values, k, limit, allowed(expanded, k, limit)) == best
            print(f"L={limit} f={f} old={direct + old[0]} full={direct + best[0]}")
    # The old grid may also get the cost right but choose the wrong tie.
    k, limit = 23, 20
    rows = ((((1 << k) - 1) ^ 0b11100, 9),)
    values = costs(rows, k, limit)
    original, expanded = sites(rows, k)
    assert optimum(values, k, limit, allowed(original, k, limit)) == (-1684, 2, 1 << 19)
    best = optimum(values, k, limit, full_grid(k))
    assert best == (-1684, 2, 1 << 5)
    assert optimum(values, k, limit, allowed(expanded, k, limit)) == best


def long_runs():
    """Use longer widths for which the expanded grid still omits interior cuts."""
    rng = Random(12719)
    reduced = original_misses = 0
    for index in range(320):
        block_count = rng.randrange(1, 6)
        lengths = [rng.randrange(2, 14) for _ in range(block_count)]
        k = sum(lengths)
        limit = min(k, rng.randrange(9, 24))
        rows = []
        for _ in range(rng.randrange(1, 6)):
            mask = 0
            for length in lengths:
                mask = (mask << length) | (((1 << length) - 1) * rng.randrange(2))
            rows.append((mask, rng.choice((1, 3, 4, 7, 8, 9, 10, 11))))
        rows = tuple(rows)
        original, expanded = sites(rows, k)
        values = costs(rows, k, limit)
        best = optimum(values, k, limit, full_grid(k))
        original_misses += bool(best[2] & ~allowed(original, k, limit))
        grid = allowed(expanded, k, limit) if limit >= 5 else full_grid(k)
        reduced += grid != full_grid(k)
        assert optimum(values, k, limit, grid) == best, (index, rows, limit)
        survivors = verify_rows(rows, k, limit, values)
        if limit >= 5:
            grid = allowed(sites(survivors, k)[1], k, limit)
            assert optimum(values, k, limit, grid) == best
    print("long runs: 320 cases,", reduced, "reduced grids,", original_misses, "original misses")
    assert reduced > 0


if __name__ == "__main__":
    check_cost()
    witness()
    small()
    long_runs()
