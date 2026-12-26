"""Check the longest-panel bound by exhaustive small cases and alternating runs."""

from itertools import product


def intervals(rows, k, width):
    """One bit per column; even an empty panel incurs the header price."""
    edges = [[] for _ in range(k)]
    for start in range(k):
        for length in range(1, min(width, k - start) + 1):
            mask = ((1 << length) - 1) << start
            counts = [(row & mask).bit_count() for row in rows]
            r = max(counts)
            if length < width or min(counts) == r:
                edges[start].append((start + length, r))
    return edges


def longest(edges):
    start = panels = slots = 0
    while start < len(edges):
        start, r = edges[start][-1]
        panels += 1
        slots += r
    return panels, slots


def optimum(edges, a, b):
    best = [0] * (len(edges) + 1)
    for i in reversed(range(len(edges))):
        best[i] = min(a + b * r + best[end] for end, r in edges[i])
    return best[0]


def enumerate_cuts(x, y, k, width):
    """Independently count two rows one column at a time, visiting every cut."""
    costs = set()
    visits = 0

    def visit(i, panels, slots):
        nonlocal visits
        if i == k:
            visits += 1
            costs.add((panels, slots))
            return
        left = right = 0
        for j in range(i, min(i + width, k)):
            left += (x >> j) & 1
            right += (y >> j) & 1
            if j - i + 1 < width or left == right:
                visit(j + 1, panels + 1, slots + max(left, right))

    visit(0, 0, 0)
    return visits, costs


def check_bound(g, greedy, exact, width, a, b):
    # No division, including when the price of every interval is zero.
    w = width - 1
    assert (2 * a + w * b) * greedy <= (2 * a + 2 * w * b) * exact
    d = max(0, w * g // 2 - (width // 2 - 1))
    assert (a * g + b * d) * greedy <= (a * g + 2 * b * d) * exact


def small_cases():
    # Four columns for the reduced alphabet, then the actual format at
    # 16 columns with empty, full, balanced and unbalanced occupancy.
    for k in range(7):
        for x, y in product(range(1 << k), repeat=2):
            yield x, y, k, 4
    for x, y in [(0, 0), (0xffff, 0xffff), (0xff, 0xff00), (0x7fff, 0x8000)]:
        yield x, y, 16, 16


def check_small():
    cases = partitions = 0
    for x, y, k, width in small_cases():
        edges = intervals((x, y), k, width)
        count, costs = enumerate_cuts(x, y, k, width)
        g, t = longest(edges)
        assert (g, t) in costs and g == min(n for n, _ in costs)
        for a, b in [(0, 1), (1, 1), (66, 16), (100, 1)]:
            exact = optimum(edges, a, b)
            assert exact == min(a * n + b * r for n, r in costs)
            check_bound(g, a * g + b * t, exact, width, a, b)
        cases += 1
        partitions += count
    print(f"exhaustive matrices={cases} partitions={partitions}")


def check_runs():
    cases = 0
    for width in (4, 6, 16):
        w = width - 1
        for n in range(1, 18):
            k = 2 * w * n
            x = sum(((1 << w) - 1) << (2 * w * i) for i in range(n))
            y = x << w
            # Duplicating either row preserves the interval constraints.
            for m in (2, 33):
                edges = intervals([x] * (m - 1) + [y], k, width)
                g, t = longest(edges)
                assert (g, t) == (2 * n, k)
                b = 16 * ((m + 31) // 32)
                pivot = b * (w * n - (width // 2 - 1))
                for a in (0, pivot - 1, pivot, pivot + 1, 66):
                    greedy = a * g + b * t
                    split = a * (2 * n + 1) + b * (w * n + width // 2 - 1)
                    exact = optimum(edges, a, b)
                    assert exact == min(greedy, split)
                    check_bound(g, greedy, exact, width, a, b)
                    cases += 1
                    if width == 16 and m == 2 and n in (1, 17) and a == 66:
                        print(f"N={n} m={m} k={k} greedy={greedy} opt={exact} ratio={greedy/exact:.6f}")
    print(f"alternating run price checks={cases}")


def check_fixed_count():
    # A zero-only prefix still costs a header. The two rows then have
    # equal occupancy in every panel of the competing partition.
    a, b = 66, 16
    for g in range(2, 37):
        x = y = 0
        k = 7
        for boundary in range(g - 1):
            half = 8 - boundary % 2
            left = ((1 << half) - 1) << k
            right = left << half
            if boundary % 2:
                left, right = right, left
            x |= left
            y |= right
            k += 2 * half
        d = 15 * g // 2 - 7
        assert x.bit_count() == y.bit_count() == d
        edges = intervals([x, y], k, 16)
        assert longest(edges) == (g, 2 * d)
        greedy = a * g + 2 * b * d
        exact = optimum(edges, a, b)
        assert exact == a * g + b * d
        check_bound(g, greedy, exact, 16, a, b)
        if g == 34:
            print(f"G={g} m=2 k={k} greedy={greedy} opt={exact} ratio={greedy/exact:.6f}")
    print("fixed count equality checks=35")


def check_32_rows():
    # 30 balanced width-16 panels, with 29 sparse width-14 panels
    # between them. Each pair of adjacent rows gets at most two turns.
    rows = [0] * 32
    k = 7
    for j in range(30):
        for i in range(32):
            rows[i] |= 0xff << (k + 8 * (i % 2))
        k += 16
        if j != 29:
            rows[2 * (j % 16) + 1] |= 0x7f << k
            rows[2 * (j % 16)] |= 0x7f << (k + 7)
            k += 14
    assert k == 893 and max(row.bit_count() for row in rows) == 254
    edges = intervals(rows, k, 16)
    g, t = longest(edges)
    assert (g, t) == (60, 886)
    greedy = 66 * g + 16 * t
    exact = optimum(edges, 66, 16)
    assert exact == 66 * g + 16 * 443
    assert (greedy, exact) == (18136, 11048)
    print(f"G={g} m=32 k={k} greedy={greedy} opt={exact} ratio={greedy/exact:.6f}")


if __name__ == "__main__":
    check_small()
    check_runs()
    check_fixed_count()
    check_32_rows()
