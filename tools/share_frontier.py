"""Share4 budgets in two-byte units. No Go implementation or timing input."""

import argparse
from collections import Counter, deque
from itertools import combinations, permutations, product
from random import Random


def costs(t, f):
    return (t * f, 3 * t * f), (t + 5 + f, 3 * t + 5 + 5 * f)


def profile(classes):
    """Capacity first, lower traffic on ties, then the three possible moves."""
    c = a = 0
    moves = [0, 0, 0]
    for t, f in classes:
        (c0, a0), (c1, a1) = sorted(costs(t, f))
        c += c0
        a += a0
        if a1 < a0:
            d = c1 - c0
            assert 1 <= d <= 3 and a0 - a1 == 4 - d
            moves[d - 1] += 1
    return c, a, tuple(moves)


def edges(rows, limit):
    """Recount exact matches from binary masks for every legal interval."""
    k = len(rows[0][0])
    patterns = [(int(bits, 2), n) for bits, n in rows]
    table = [[] for _ in range(k + 1)]
    for j in range(1, k + 1):
        for i in range(max(0, j - limit), j):
            mask = ((1 << (j - i)) - 1) << (k - j)
            freq = Counter()
            for bits, n in patterns:
                x = bits & mask
                if x:
                    freq[x] += n
            table[j].append((i, profile((x.bit_count(), f) for x, f in freq.items())))
    return table


def relax(dst, src, gap, base, moves):
    """Min-plus convolution with three finite arithmetic progressions."""
    for step, count in enumerate(moves, 1):
        if gap >= len(dst):
            break
        if count == 0 and step > 1:
            continue
        gain = 4 - step
        for residue in range(step):
            window = deque()
            for m, x in enumerate(range(residue, len(dst) - gap, step)):
                while window and window[0][0] < m - count:
                    window.popleft()
                value = src[x] + m * gain
                while window and window[-1][1] >= value:
                    window.pop()
                window.append((m, value))
                dst[gap + x] = min(dst[gap + x], base + window[0][1] - m * gain)
        gap += step * count
        base -= gain * count


def frontier(table, extra=None):
    """Return the Pareto costs within 'extra' units of minimum capacity."""
    cheapest = [0]
    least_io = [(0, 0)]
    for incoming in table[1:]:
        cheapest.append(min(cheapest[i] + p[0] for i, p in incoming))
        ends = []
        for i, (c, a, moves) in incoming:
            a += least_io[i][0] - sum((4 - d) * n for d, n in enumerate(moves, 1))
            c += least_io[i][1] + sum(d * n for d, n in enumerate(moves, 1))
            ends.append((a, c))
        least_io.append(min(ends))
    max_extra = least_io[-1][1] - cheapest[-1]
    if extra is not None:
        if extra < 0:
            return []
        max_extra = min(max_extra, extra)
    dp = [[0] * (max_extra + 1)]
    for j, incoming in enumerate(table[1:], 1):
        out = [float("inf")] * (max_extra + 1)
        for i, (c, a, moves) in incoming:
            gap = cheapest[i] + c - cheapest[j]
            assert gap >= 0
            relax(out, dp[i], gap, a, moves)
        dp.append(out)
    return [(cheapest[-1] + d, a) for d, a in enumerate(dp[-1])
            if not d or a < dp[-1][d - 1]]


def supported(points):
    """Keep every point minimizing some linear cost, including ties."""
    hull = []
    for c, a in points:
        while len(hull) >= 2:
            x, y = hull[-2]
            u, v = hull[-1]
            if (y - v) * (c - u) >= (v - a) * (u - x):
                break
            hull.pop()
        hull.append((c, a))
    return hull


def pareto(points):
    result = []
    for c, a in sorted(points):
        if not result or a < result[-1][1]:
            result.append((c, a))
    return result


def choices(rows, i, j):
    """Separate oracle, using substrings and directly counting individual bytes."""
    counts = Counter()
    for bits, copies in rows:
        counts[bits[i:j]] += copies
    for pattern, f in counts.items():
        t = pattern.count("1")
        if t:
            direct = (2 * f * t, 6 * f * t)
            shared = (2 * t + 2 + 2 * f + 8, 6 * t + 2 + 8 + (2 + 8) * f)
            yield direct, shared


def exhaustive(rows, limit):
    """Enumerate every cut and every direct/shared combination, even losses."""
    k = len(rows[0][0])
    points = set()
    plans = 0
    for mask in range(1 << (k - 1)):
        ends = [0] + [i for i in range(1, k) if mask & (1 << (i - 1))] + [k]
        intervals = list(zip(ends, ends[1:]))
        if any(j - i > limit for i, j in intervals):
            continue
        options = [pair for i, j in intervals for pair in choices(rows, i, j)]
        for plan in product(*options):
            plans += 1
            points.add((sum(c for c, _ in plan) // 2, sum(a for _, a in plan) // 2))
    return pareto(points), plans


def separate_frontier(rows):
    """Unbounded Pareto DP, without profiles, residue queues or budget shifts."""
    prefixes = [[(0, 0)]]
    for j in range(1, len(rows[0][0]) + 1):
        candidates = []
        for i in range(j):
            current = prefixes[i]
            for choices_for_class in choices(rows, i, j):
                current = pareto((c + u, a + v) for c, a in current
                                 for u, v in choices_for_class)
            candidates.extend(current)
        prefixes.append(pareto(candidates))
    return [(c // 2, a // 2) for c, a in prefixes[-1]]


def headers(rows):
    return 4 * sum(n * max(1, (bits.count("1") + 4093) // 4094) for bits, n in rows)


def check_types():
    conflict = {}
    for t in range(1, 257):
        for f in range(1, 513):
            (c, a), (u, v) = sorted(costs(t, f))
            if v < a:
                conflict[f, t] = u - c, a - v
    assert conflict == {(2, 6): (1, 3), (8, 2): (1, 3), (9, 2): (2, 2), (10, 2): (3, 1)}


def check_queues():
    rng = Random(371)
    for _ in range(512):
        n = rng.randrange(1, 70)
        src = sorted((rng.randrange(500, 800) for _ in range(n)), reverse=True)
        gap = rng.randrange(n + 2)
        counts = tuple(rng.randrange(7) for _ in range(3))
        dst = [10000] * n
        relax(dst, src, gap, 200, counts)
        brute = [10000] * n
        for x, y, z in product(*(range(count + 1) for count in counts)):
            offset = gap + x + 2 * y + 3 * z
            for b in range(offset, n):
                brute[b] = min(brute[b], 200 + src[b - offset] - 3 * x - 2 * y - z)
        assert brute == dst


def check_small():
    examples = [
        ([("111111", 2), ("111010", 4)], [(24, 74), (25, 73), (26, 70)]),
        ([("111111", 2), ("110000", 7)], [(24, 80), (26, 78), (27, 75)]),
        ([("1111", 5), ("1100", 8), ("0011", 8)],
         [(40, 152), (44, 144), (45, 141), (46, 138)]),
    ]
    for rows, expect in examples:
        k = len(rows[0][0])
        for limit in range(1, k + 1):
            actual, plans = exhaustive(rows, limit)
            table = edges(rows, limit)
            assert frontier(table) == actual
            for extra_bytes in range(-1, 2 * (actual[-1][0] - actual[0][0]) + 3):
                cap = headers(rows) + 2 * actual[0][0] + extra_bytes
                assert frontier(table, extra_bytes // 2) == [
                    (c, a) for c, a in actual if headers(rows) + 2 * c <= cap]
        assert actual == expect and supported(actual) == [actual[0], actual[-1]]
        print(f"rows={rows} all_plans={plans} (bytes,io_bytes)="
              f"{[(headers(rows) + 2*c, 2*a) for c, a in actual]}")
    assert frontier(edges([("000", 2)], 3)) == [(0, 0)]
    assert supported([(0, 5), (2, 3), (3, 2)]) == [(0, 5), (2, 3), (3, 2)]


def block_rows(width, blocks, copies):
    pats = [format((1 << i) | (1 << j), f"0{width}b")
            for i, j in combinations(range(width), 2)]
    rows = [(p * blocks, copies) for p in pats]
    empty = "0" * width
    for i in range(blocks - 1):
        rows.extend((empty * i + p + q + empty * (blocks - 2 - i), 3)
                    for p, q in permutations(pats, 2))
    return rows


def shared_witness(rows, widths):
    """Count left bytes, workspace bytes and traffic for a given all-shared cut."""
    i = io = work = 0
    left = headers(rows)
    for width in widths:
        for _, (capacity, traffic) in choices(rows, i, i + width):
            left += capacity - 8
            work += 8
            io += traffic
        i += width
    assert i == len(rows[0][0])
    return left, work, io


def check_blocks():
    rows = block_rows(5, 5, 41)
    table = edges(rows, 25)
    points = frontier(table)
    assert points == separate_frontier(rows)
    assert len(points) == 12 and supported(points) == [(4560, 21600), (4880, 13920)]
    assert headers(rows) == 5960
    assert frontier(table, 620 // 2)[-1] == (4870, 15950)
    assert frontier(table, 619 // 2)[-1] == (4842, 17422)
    left, work, io = shared_witness(rows, (5, 20))
    assert (left + work, io) == (15700, 31900)
    print(f"25 columns (C,A)={points}")


def check_large():
    rows = block_rows(6, 16, 71)
    assert headers(rows) == 42060
    points = frontier(edges(rows, 96))
    assert len(points) == 549
    assert supported(points) == [(37620, 182340), (39420, 107640)]
    assert points[-3:] == [(39370, 116790), (39405, 112785), (39420, 107640)]
    # Strictly above the chord. No tie-breaking rule can select an interior point.
    for c, a in points[1:-1]:
        assert (182340 - a) * 1800 < 74700 * (c - 37620)
    for widths, want in [
        ((6,) * 16, (115380, 1920, 364680)),
        ((6, 90), (96990, 23880, 225570)),
        ((96,), (95580, 25320, 215280)),
    ]:
        assert shared_witness(rows, widths) == want
        print(f"96 columns widths={widths} (left,work,traffic)={want}")


if __name__ == "__main__":
    if not __debug__:
        raise SystemExit("the checks require Python assertions")
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--extended", action="store_true", help="also check 96 columns")
    args = parser.parse_args()
    check_types()
    check_queues()
    check_small()
    check_blocks()
    if args.extended:
        check_large()
