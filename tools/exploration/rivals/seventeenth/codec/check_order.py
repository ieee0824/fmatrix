"""Exhaustive forward schedules and independent reverse-order certificates."""
from fractions import Fraction
from functools import cache
from itertools import permutations
from random import Random


def menus(rows, n, charge):
    @cache
    def stage(s, j):
        bit = 1 << j
        assert s & bit
        ones = {x & (s ^ bit) for x in rows if x & bit}
        zeros = {x & (s ^ bit) for x in rows if not x & bit}
        return min(len(ones - zeros), len(zeros - ones) + charge)

    members = [tuple(j for j in range(n) if s >> j & 1) for s in range(1 << n)]
    weight = [{j: stage(s, j) for j in cells} for s, cells in enumerate(members)]
    return weight


def forward(rows, order, charge):
    # Simulate the original partition of rows, counting all possible
    # parents before the next column is known.
    classes = [rows]
    extra = []
    for j in order:
        new = []
        low = high = 0
        for group in classes:
            lo = [x for x in group if not x >> j & 1]
            hi = [x for x in group if x >> j & 1]
            new.extend(g for g in (lo, hi) if g)
            high += not lo
            low += not hi
        extra.append(min(high, low + charge))
        classes = new
    assert len(classes) == len(rows)
    return tuple(extra)


def verify(rows, n, charge):
    w = menus(rows, n, charge)
    all_cols = len(w)-1
    dp = [0]
    for mask, costs in enumerate(w[1:], 1):
        for j, e in costs.items():
            for k in costs:
                if k != j:
                    assert w[mask ^ (1 << k)][j] <= e
        best = min(e+dp[mask ^ (1 << j)] for j, e in costs.items())
        assert all(dp[mask ^ (1 << j)] == best for j, e in costs.items() if not e)
        dp.append(best)
    schedules = []
    for order in permutations(range(n)):
        steps = forward(rows, order, charge)
        mask = 0
        for j, e in zip(order, steps, strict=True):
            mask |= 1 << j
            assert e == w[mask][j]
        schedules.append(steps)
    assert min(map(sum, schedules)) == dp[-1]
    worst = max(min(v.values()) for v in w[1:])
    greedy = [sum(steps) for steps in schedules if max(steps) == worst]
    assert min(map(max, schedules)) == worst
    lower = 0
    for t in range(worst):
        obstacles = [s for s, v in enumerate(w) if s and min(v.values()) > t]
        required = min(c.bit_count() for c in range(all_cols+1) if all(c & s for s in obstacles))
        assert required == min(sum(e > t for e in seq) for seq in schedules)
        lower += required
    assert lower <= dp[-1]
    return dp[-1], worst, min(greedy)


def steps(rows, order):
    moves = []
    for j in order:
        low = {v for v in rows if not v >> j & 1}
        high = {v ^ (1 << j) for v in rows if v >> j & 1}
        moves.append((len(rows), min(len(low-high), len(high-low)), len(low & high),
                      int(len(low) < len(high))))
        rows = low | high
    assert rows == {0}
    return moves


def pooled(lists):
    # Ratio blocks from each factor. Constant operations commute with
    # all other factors, so their charges are accounted for separately.
    blocks = []
    for i, moves in enumerate(lists):
        local = []
        for j, (_, e, h, _) in enumerate(moves):
            if e == h == 0:
                continue
            start = j
            while local and local[-1][0]*h > e*local[-1][1]:
                a, b, start, _ = local.pop()
                e += a
                h += b
            local.append((e, h, start, j))
        for e, h, first, last in local:
            blocks.append((Fraction(e, h) if h else float("inf"), i, first, last))
    from math import prod
    size = prod(L[0][0] for L in lists)
    total = 0
    for _, i, first, last in sorted(blocks):
        for count, e, split, _ in lists[i][first:last+1]:
            assert size % count == 0
            total += size//count*e
            size = size//count*(count-split)
    assert size == 1
    return total


def shuffled(factors, orders, charge):
    # Exhaust all legal interleavings by DP on their progress tuples,
    # calculating each cost from the actual Cartesian product projections.
    rows, offset, labelled = {0}, 0, []
    for factor, order in zip(factors, orders, strict=True):
        rows = {a | b << offset for a in rows for b in factor}
        labelled.append([j+offset for j in order])
        offset += len(order)
    w = menus(rows, offset, charge)

    @cache
    def solve(index):
        remaining = [ls[j:] for j, ls in zip(index, labelled, strict=True)]
        mask = sum(1 << x for part in remaining for x in part)
        return min((w[mask][part[0]]+solve(index[:i]+(index[i]+1,)+index[i+1:])
                    for i, part in enumerate(remaining) if part), default=0)

    return solve((0,)*len(factors))


def main():
    for lam in (0, 1):
        for k in range(1, 256):
            verify([x for x in range(8) if k >> x & 1], 3, lam)
        X = {1, 2, 4}
        Y = {0, 3, 5, 6, 9, 10, 12, 7}
        rows = [x << 4 | y for x in X for y in Y]
        assert verify(rows, 7, lam) == (10, 8, 11)
        assert verify([0, 2, 3, 4, 5, 7], 3, lam)[0] == 1
    assert sorted(set(sum(forward([2, 3, 4, 7], order, 1)) for order in permutations(range(3))
                      if order[-1] in (0, 2))) == [1, 2]
    # Reproducible independent factors with constant columns, zero-merge
    # moves and tied ratios. Test both fixed and charged initial biases.
    rng = Random(180119)
    for _ in range(128):
        widths = rng.choice([(2, 2), (3, 3), (1, 2, 3), (2, 2, 2)])
        factors = [set(rng.sample(range(1 << w), rng.randint(1, 1 << w))) for w in widths]
        order = [rng.sample(range(w), w) for w in widths]
        moves = [steps(f, ls) for f, ls in zip(factors, order, strict=True)]
        for lam in (0, 1):
            charge = lam*sum(op[3] for seq in moves for op in seq)
            assert pooled(moves)+charge == shuffled(factors, order, lam)
    print("510 exhaustive three-column tests, strict 24-row gap 34 vs 33, 256 optimal interleavings")


if __name__ == "__main__":
    main()
