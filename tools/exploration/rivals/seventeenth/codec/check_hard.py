"""Independent exact search for the two-column instances in GRID.md §8."""

from argparse import ArgumentParser
from collections import Counter
from itertools import product


BITS = (0, 1)
SIGNS = (1, -1)


def make_grid(w, grouped, side=None):
    """Cells are packed as 2*X + Y. First index is the outer axis."""
    p, q = len(w), len(w[0])

    def margin(n):
        if side is not None:
            tail = [2, 1, 1, 1] if grouped else [2, 1]
            rest = side - 2 * n - len(tail)
            assert rest >= 0 and rest % 2 == 0
            return [2] * (rest // 2) + [0] * (rest // 2) + tail
        count = 4 * n + (3 if grouped else 2)
        return [2] * count + [0] * count + ([3] if grouped else [2, 1])

    right = margin(q)
    grid = []
    for row in w:
        assert len(row) == q and all(v in SIGNS for v in row)
        for alpha in SIGNS:
            cells = [2 * (beta < 0) + (alpha * v < 0)
                     for v in row for beta in SIGNS]
            grid.append(cells + right)
    for pair in margin(p):
        swapped = 2 * (pair & 1) + (pair >> 1)
        grid.append([swapped] * (2 * q) + [0] * len(right))
    if side is not None:
        g = [int(t >= side // 2 and t % 2 == 0) for t in range(side)]
        grid = [[z ^ (2 * g[i] + g[j]) for j, z in enumerate(row)]
                for i, row in enumerate(grid)]
    return grid


def same_axis(grid, costs, px, py):
    """Enumerate all four joint predictions independently on every line."""
    answer, x, y = px + py, [], []
    for row in grid:
        best, bit_x, bit_y = min(
            ((u != px) + (v != py) + sum(costs[z ^ (2 * u + v)] for z in row), u, v)
            for u, v in product(BITS, repeat=2)
        )
        x.append(bit_x)
        y.append(bit_y)
        answer += best
    return answer, x, y, 0


def different_axes(grid, costs, px, py):
    """X varies by row, Y by column. Enumerate the shorter side."""
    if len(grid) > len(grid[0]):
        # Transpose the grid AND exchange the two source columns.
        swapped = [[2 * (z & 1) + (z >> 1) for z in row] for row in zip(*grid)]
        value, y, x, width = different_axes(swapped, costs, py, px)
        return value, x, y, width

    # For every assignment on the other side bound the cost of x_i: 0 -> 1.
    # Ties may be resolved by fixing either weakly dominant bit.
    allowed = []
    for row in grid:
        lo = hi = 1 - 2 * px
        for z in row:
            d0 = costs[z ^ 2] - costs[z]
            d1 = costs[z ^ 3] - costs[z ^ 1]
            lo += min(d0, d1)
            hi += max(d0, d1)
        allowed.append((0,) if lo >= 0 else (1,) if hi <= 0 else BITS)

    best = None
    cols = list(zip(*grid))
    for x in product(*allowed):
        value = px + py + sum(u != px for u in x)
        y = []
        for col in cols:
            f0, f1 = py, 1 - py
            for z, u in zip(col, x):
                diff = z ^ (2 * u)
                f0 += costs[diff]
                f1 += costs[diff ^ 1]
            value += min(f0, f1)
            y.append(int(f1 < f0))
        if best is None or value < best[0]:
            best = value, x, y
    return (*best, allowed.count(BITS))


def replay(grid, grouped, mode, x, y):
    """Recount by recording signed differences, then recover the true bits."""
    ax, ay, px, py = mode
    shape = len(grid), len(grid[0])
    assert (len(x), len(y)) == (shape[ax], shape[ay])
    dx = [u - px for u in x]
    dy = [v - py for v in y]
    value = px + py + sum(map(abs, dx)) + sum(map(abs, dy))
    for i, row in enumerate(grid):
        for j, z in enumerate(row):
            index = i, j
            ux, uy = px + dx[index[ax]], py + dy[index[ay]]
            cx, cy = (z >> 1) - ux, (z & 1) - uy
            n = abs(cx) + abs(cy)
            if n:
                value += 3 + n if grouped else min(3 * n, 3 + n)
            assert 2 * (ux + cx) + (uy + cy) == z
    return value


def exact(grid, grouped):
    """All axes and both baselines, without assuming the form of the optimum."""
    single = 4 if grouped else 3
    costs = (0, single, single, 5)
    transposed = list(zip(*grid))
    values, widths = {}, []
    for mode in product(BITS, repeat=4):
        ax, ay, px, py = mode
        lines = grid if ax == 0 else transposed
        solve = same_axis if ax == ay else different_axes
        value, x, y, width = solve(lines, costs, px, py)
        assert value == replay(grid, grouped, mode, x, y)
        values[mode] = value
        if ax != ay:
            widths.append(width)
    return values, max(widths)


def reduced(grid, grouped):
    """All 2^8 predicted core masks and their actual margin and record costs."""
    pred = (0, 1, 2, 3)
    charge = (0, 4, 4, 5) if grouped else (0, 3, 3, 5)
    # Each line uses its own bit up to index 3, then a fixed zero at index 4.
    # Tabulate costs on these 25 rectangles from the raw cells.
    cost = [[[0] * 4 for _ in range(5)] for _ in range(5)]
    for i, row in enumerate(grid):
        for j, z in enumerate(row):
            block = cost[min(i, 4)][min(j, 4)]
            for guess in pred:
                block[guess] += charge[z ^ guess]
    best = None
    for bits in product(BITS, repeat=8):
        x, y = bits[:4] + (0,), bits[4:] + (0,)
        value = sum(bits) + sum(cost[i][j][2 * u + v]
                                for i, u in enumerate(x) for j, v in enumerate(y))
        if best is None or value < best[0]:
            best = value, bits
    return best


def price_bound(grid, grouped, guarded=False):
    """Use twice the prices in §8.4 and minimize over both axes and baselines."""
    margin = ((6, 0), (0, 6)) if grouped else ((4, 0), (2, 4))
    price = []
    for i, row in enumerate(grid):
        line = []
        for j, z in enumerate(row):
            if guarded:
                z ^= 2 * (i >= len(grid) // 2 and i % 2 == 0)
                z ^= j >= len(row) // 2 and j % 2 == 0
            if i < 4 and j < 4:
                pair = (3, 3)
            elif i < 4:
                pair = margin[z & 1]
            elif j < 4:
                pair = margin[z >> 1][::-1]
            else:
                pair = (0, 0)
            assert sum(pair) <= 6 and min(pair) >= 0 and (grouped or max(pair) <= 4)
            line.append(pair)
        price.append(line)
    lower = 0
    for c in BITS:
        candidates = []
        for axis, p in product(BITS, repeat=2):
            groups = [[2 * p, 2 * (1 - p)] for _ in range((len(grid), len(grid[0]))[axis])]
            for i, row in enumerate(grid):
                for j, z in enumerate(row):
                    truth = (z >> (1 - c)) & 1
                    groups[(i, j)[axis]][1 - truth] += 2 + price[i][j][c]
            candidates.append(2 * p + sum(map(min, groups)))
        lower += min(candidates)
    return lower


def projected_bounds(bits):
    """Exact table+unit-error costs per axis for every split of a 2-power."""
    def line_cost(counts, length):
        base_zero, base_one = 0, 1
        for w in counts:
            base_zero += min(w, 1 + length - w)
            base_one += min(1 + w, length - w)
        return min(base_zero, base_one)

    m = len(bits)
    assert m and m & (m - 1) == 0
    outer, inner = {}, {}
    counts = bits
    while True:
        b = m // len(counts)
        outer[b] = line_cost(counts, b)
        if b == m:
            break
        counts = [u + v for u, v in zip(counts[::2], counts[1::2])]
    counts = bits
    while True:
        b = len(counts)
        inner[b] = line_cost(counts, m // b)
        if b == 1:
            break
        counts = [u + v for u, v in zip(counts[:b // 2], counts[b // 2:])]
    return {b: (outer[b], inner[b]) for b in outer}


def check_square():
    """Test a free choice of all 15 splits, even 1 by m and m by 1."""
    d = 128
    for grouped in (True, False):
        single = 4 if grouped else 3
        costs = (0, single, single, 5)
        histogram, max_free = Counter(), 0
        for signs in product(SIGNS, repeat=4):
            grid = make_grid((signs[:2], signs[2:]), grouped, d)
            assert len(grid) == d and all(len(row) == d for row in grid)
            values = []
            for px, py in product(BITS, repeat=2):
                value, x, y, width = different_axes(grid, costs, px, py)
                assert value == replay(grid, grouped, (0, 1, px, py), x, y)
                max_free = max(max_free, width)
                values.append(value)
            best = min(values)
            assert values[0] == best
            # No assumption on which axis or baseline should lose. Verify
            # every other choice using its true cell mismatches at unit cost.
            xb = projected_bounds([z >> 1 for row in grid for z in row])
            yb = projected_bounds([z & 1 for row in grid for z in row])
            assert xb.keys() == yb.keys() and len(xb) == 15
            for b in xb:
                a = d * d // b
                for ax, ay in product(BITS, repeat=2):
                    if (b, ax, ay) == (d, 0, 1):
                        continue
                    lower = xb[b][ax] + yb[b][ay]
                    assert lower > best
                    assert lower + 4 + 9 * (a + b) > best + 4 + 18 * d
            baseline = 2152 if grouped else 1616
            assert price_bound(grid, grouped, guarded=True) == 2 * baseline
            frustrated = signs.count(-1) % 2
            assert best == baseline + (6 if grouped else 2) * frustrated
            histogram[best] += 1
        assert max_free <= 4
        print("square", "grouped" if grouped else "mixed", "splits", len(xb),
              "max_free", max_free, "costs", dict(sorted(histogram.items())))


def check():
    for grouped in (True, False):
        histogram, max_free = Counter(), 0
        for signs in product(SIGNS, repeat=4):
            w = signs[:2], signs[2:]
            grid = make_grid(w, grouped)
            side = 27 if grouped else 26
            assert len(grid) == side and all(len(row) == side for row in grid)
            values, free = exact(grid, grouped)
            max_free = max(max_free, free)
            value, bits = reduced(grid, grouped)
            assert value == min(values.values()) == values[0, 1, 0, 0]
            phi = max(sum(w[i][j] * s[i] * s[2 + j]
                          for i, j in product(BITS, repeat=2))
                      for s in product(SIGNS, repeat=4))
            u = [bits[2 * i + 1] - bits[2 * i] for i in BITS]
            v = [bits[5 + 2 * j] - bits[4 + 2 * j] for j in BITS]
            assert sum(w[i][j] * u[i] * v[j] for i, j in product(BITS, repeat=2)) == phi
            assert value == (444 - 3 * phi if grouped else 332 - phi)
            assert price_bound(grid, grouped) == 2 * (432 if grouped else 328)
            histogram[value] += 1
        assert histogram == ({432: 8, 438: 8} if grouped else {328: 8, 330: 8})
        assert max_free <= 4
        print("grouped" if grouped else "mixed", "matrices", sum(histogram.values()),
              "modes", 16 * sum(histogram.values()), "max_free", max_free,
              "costs", dict(sorted(histogram.items())))


if __name__ == "__main__":
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--square", action="store_true",
                        help="also check all 16 sign matrices and all 15 splits of 128 squared")
    args = parser.parse_args()
    check()
    if args.square:
        check_square()
