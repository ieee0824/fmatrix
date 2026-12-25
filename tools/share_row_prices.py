#!/usr/bin/env python3
"""Exhaustive check of row-dependent Share4 prices. Python 3.10+, no timings."""

from argparse import ArgumentParser
from collections import Counter, defaultdict
from dataclasses import dataclass
from itertools import combinations_with_replacement
from typing import NamedTuple


def residual(u):
    h, v = divmod(u, 4094)
    return 66 * h + 16 * bool(v) + (-v) % 256 + 24 * (v % 4)


def direct(u):
    # Independent of the formula in residual(). One hardware header.
    return bool(u) + 16 * ((u + 255) // 256) + 18 * (u // 4) + 6 * (u % 4)


def build(t):
    return {2: 14, 3: 20}.get(t, 5 * t + 8 - t % 2)


class Plan(NamedTuple):
    u: tuple
    raw: int
    steps: int
    storage: int
    traffic: int
    base: int
    cuts: int


class Reach(NamedTuple):
    n: tuple
    cover: tuple
    match: tuple
    single: tuple
    duplicate: tuple


def row_info(rows, copies, width, limit):
    """C = union of pairs, M = maximum disjoint pairs/triples, T = one block."""
    supports = [tuple(j for j in range(width) if x >> j & 1) for x in rows]
    times = Counter(supports)
    freq = Counter()
    for p in supports:
        for j in range(len(p)):
            for i in range(j):
                if p[j] - p[i] < limit:
                    freq[p[i:j + 1]] += copies
    result = []
    for p in supports:
        dp = [0]
        covered = set()
        single = 0
        for j in range(1, len(p) + 1):
            best = dp[-1]
            for i in range(j - 1):
                if freq[p[i:j]] < 2:
                    continue
                single = max(single, j - i)
                if j - i == 2:
                    covered.update(p[i:j])
                if j - i <= 3:
                    best = max(best, dp[i] + j - i)
            dp.append(best)
        result.append((len(p), len(covered), dp[-1], single, times[p] * copies > 1))
    return Reach(*zip(*result))


def enumerate_plans(rows, copies, width, limit, info):
    """Every partition and class choice, ordered to reproduce the tie rules."""
    plans = []
    union = [0] * len(rows)
    longest = [0] * len(rows)
    for cuts in sorted(range(1 << (width - 1)), key=lambda c: (c.bit_count(), c)):
        starts = [0] + [j for j in range(1, width) if cuts >> (j - 1) & 1]
        windows = list(zip(starts, starts[1:] + [width]))
        if any(right - left > limit for left, right in windows):
            continue
        classes = []
        for left, right in windows:
            groups = defaultdict(list)
            mask = (1 << right) - (1 << left)
            for i, x in enumerate(rows):
                groups[x & mask].append(i)
            for pattern, users in groups.items():
                t = pattern.bit_count()
                if t < 2 or copies * len(users) < 2:
                    continue
                for i in users:
                    union[i] |= pattern
                    longest[i] = max(longest[i], t)
                classes.append((t, users))
        for choice in range(1 << len(classes)):
            u, r = list(info.n), [0] * len(rows)
            setup = terms = 0
            for j, (t, users) in enumerate(classes):
                if choice >> j & 1:
                    setup += build(t)
                    terms += t
                    for i in users:
                        u[i] -= t
                        r[i] += 1
            d = choice.bit_count()
            raw, refs = copies * sum(u), copies * sum(r)
            steps = setup + 4 * bool(d) + 9 * refs
            steps += copies * sum(16 + direct(x) + 4 * bool(y) for x, y in zip(u, r))
            storage = raw + terms + 5 * d + refs
            traffic = 3 * (raw + terms) + 5 * (d + refs)
            base = 73 * raw + 144 * refs + 16 * setup
            plans.append(Plan(tuple(u), raw, steps, storage, traffic, base, cuts))
    assert tuple(x.bit_count() for x in union) == info.cover
    assert tuple(longest) == info.single
    assert tuple(n - min(p.u[i] for p in plans) for i, n in enumerate(info.n)) == info.match
    return plans


def relaxation(n, cover, a):
    value, best = residual(n) - a * n, n
    for u in range(n - cover, n - 1):
        v = 64 + residual(u) - a * u
        if v < value:
            value, best = v, u
    return value, best


def quote(plans, copies, n, cover, prices):
    def proxy(p):
        return p.base + copies * sum(a * u for a, u in zip(prices, p.u))

    winner = min(plans, key=proxy)
    correction, count = zip(*(relaxation(*args) for args in zip(n, cover, prices)))
    num = proxy(winner) + 64 + copies * sum(correction)
    lower = min(plans[0].steps, 16 * copies * len(n) + (num + 15) // 16)
    return lower, winner, winner.raw - copies * sum(count)


def by_column(rows, copies, width, limit, prices):
    """Check the incremental class sums using tiny bit masks as class labels."""
    cols = [[i for i, row in enumerate(rows) if row >> j & 1] for j in range(width)]
    best = [(0, 0, 0)] + [(float("inf"), 0, 0)] * width
    for start in range(width):
        labels = defaultdict(int)
        classes = defaultdict(lambda: (0, 0))

        def change(mask, delta, weight):
            t = mask.bit_count()
            f, s = classes[mask]

            def cost(users, total):
                if users < 2 or t < 2:
                    return t * total
                return min(t * total, 144 * users + 16 * build(t))

            new = f + delta, s + delta * weight
            classes[mask] = new
            return cost(*new) - cost(f, s)

        score, parts, cuts = best[start]
        if start:
            cuts |= 1 << (start - 1)
        for j in range(start, min(width, start + limit)):
            for i in cols[j]:
                old = labels[i]
                new = old | (1 << j)
                labels[i] = new
                if old:
                    score += change(old, -copies, 73 + prices[i])
                score += change(new, copies, 73 + prices[i])
            best[j + 1] = min(best[j + 1], (score, parts + 1, cuts))
    return best[-1]


def baseline(plans, copies, info):
    # PickShare4's five initial candidates plus the same bisection as TestDualFour.
    menu = [plans[0], min(plans, key=lambda p: p.storage), min(plans, key=lambda p: p.traffic),
            min(plans, key=lambda p: 7 * p.storage + 2 * p.traffic)]

    def uniform(a):
        return quote(plans, copies, info.n, info.cover, (a,) * len(info.n))

    lower, winner, _ = uniform(0)
    upper = min(p.steps for p in menu + [winner])
    left, right = 1, 128
    while left <= right and lower < upper:
        a = (left + right) // 2
        lo, winner, slope = uniform(a)
        lower, upper = max(lower, lo), min(upper, winner.steps)
        if slope == 0:
            break
        if slope > 0:
            left = a + 1
        else:
            right = a - 1
    return lower, upper


def secant(n, z):
    if z < 2:
        return 0
    num = residual(n) - 64 - residual(n - z)
    return (2 * num + z) // (2 * z)  # nearest integer, half toward +infinity


def trials(info):
    high = residual(1)
    n, cover, match, single, duplicate = info
    yield "A", tuple(high if d else -73 for d in duplicate), cover
    yield "B", tuple(high if x == c else 0 for x, c in zip(n, cover)), cover
    # A pair can only disappear as a whole. No one-term tail is possible.
    yield "B2", tuple((secant(x, x) if x == 2 else high) if x == c else 0
                      for x, c in zip(n, cover)), cover
    yield "B(M)", tuple(high if x == m else 0 for x, m in zip(n, match)), match
    yield "128", (128,) * len(n), cover
    yield "295", (high,) * len(n), cover
    for name, z in [("n", n), ("C", cover), ("M", match), ("T", single)]:
        # T can underestimate total sharing. It never enters the lower bound.
        yield "S(" + name + ")", tuple(map(secant, n, z)), match if name == "M" else cover
    yield "tuned4", tuple(high if x == m == 4 else secant(x, m)
                          for x, m in zip(n, match)), match


@dataclass
class Totals:
    loss: int = 0
    gap: int = 0
    certified: int = 0
    exact: int = 0
    worst: int = 0
    improved: int = 0

    def add(self, lower, upper, opt, old):
        assert lower <= opt <= upper <= old
        self.loss += upper - opt
        self.gap += upper - lower
        self.certified += lower == upper
        self.exact += upper == opt
        self.worst = max(self.worst, upper - opt)
        self.improved += upper < old


def check(width, copies, dataset, other=False):
    totals = defaultdict(Totals)
    cases = count = 0
    for rows in dataset:
        info = row_info(rows, copies, width, width)
        plans = enumerate_plans(rows, copies, width, width, info)
        cases += 1
        count += len(plans)
        opt = min(plans, key=lambda p: p.steps)
        lo, hi = baseline(plans, copies, info)
        totals["old"].add(lo, hi, opt.steps, hi)
        result = {}
        for name, prices, reach in trials(info):
            bound, plan, _ = quote(plans, copies, info.n, reach, prices)
            result[name] = bound, plan
            totals[name].add(max(lo, bound), min(hi, plan.steps), opt.steps, hi)
        for name in ["A+B", "A+B+S(C)", "A+B+S(M)", "A+B2", "A+B2+S(C)", "A+B2+S(M)"]:
            bounds, candidates = zip(*(result[x] for x in name.split("+")))
            totals[name].add(max(lo, *bounds), min(hi, *(p.steps for p in candidates)),
                             opt.steps, hi)
        if rows == (3, 7, 31, 31) and copies == 1:
            assert (hi, opt.steps, opt.cuts, opt.u) == (190, 188, 4, (2, 0, 0, 0))
            assert [result[x][1].steps for x in ("A", "B", "S(M)")] == [190, 195, 195]
    print(f"k={width} copies={copies} cases={cases} plans={count}")
    print("trial       loss    gap  certified  exact  worst  improved")
    for name, t in totals.items():
        print(f"{name:10} {t.loss:5} {t.gap:6} {t.certified:10} {t.exact:6} "
              f"{t.worst:6} {t.improved:9}")
    if width == 4:
        expected = {1: (33442, 1042, 10633, 1868, 2845, 21),
                    3: (68916, 2952, 3245, 2983, 2988, 41),
                    10: (68916, 0, 0, 3060, 3060, 0)}
        old = totals["old"]
        assert cases == 3060
        assert (count, old.loss, old.gap, old.certified, old.exact, old.worst) == expected[copies]
        assert totals["A+B"].exact == totals["A+B2"].exact == cases
    elif other:
        assert cases == 40920
        assert [totals[x].loss for x in ("old", "A+B", "A+B+S(M)")] == [13575, 60, 0]
    else:
        assert cases == 5456
        assert [totals[x].loss for x in ("old", "A+B", "A+B+S(M)")] == [4297, 8, 4]
    assert totals["A+B2+S(M)"].exact == cases


def main():
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--all-five", action="store_true", help="also check cases without a full row")
    args = parser.parse_args()
    for u in range(4095):
        assert 16 * direct(u) == 73 * u + residual(u)
    # The two counterexamples C > M and M > T, also checked for shorter windows.
    for rows in [(7, 3, 6), (15, 3, 12), (0, 5, 7, 5)]:
        for limit in range(1, 5):
            info = row_info(rows, 1, 4, limit)
            plans = enumerate_plans(rows, 1, 4, limit, info)
            for _, prices, reach in trials(info):
                _, p, _ = quote(plans, 1, info.n, reach, prices)
                value = p.base + sum(a * u for a, u in zip(prices, p.u))
                assert by_column(rows, 1, 4, limit, prices) == (value, p.cuts.bit_count() + 1, p.cuts)
    # A longer witness where all three additional prices miss the best plan.
    rows = (1, 15, 31, 63)
    info = row_info(rows, 1, 6, 6)
    plans = enumerate_plans(rows, 1, 6, 6, info)
    opt = min(plans, key=lambda p: p.steps)
    assert (opt.steps, opt.cuts, opt.u) == (207, 16, (1, 4, 0, 1))
    assert baseline(plans, 1, info)[1] == 210
    for name, prices, reach in trials(info):
        if name in ("A", "B2", "S(M)"):
            bound, p, _ = quote(plans, 1, info.n, reach, prices)
            assert bound <= opt.steps < p.steps == 210
    for copies in [1, 3, 10]:
        check(4, copies, combinations_with_replacement(range(1, 16), 4))
    check(5, 1, (r + (31,) for r in combinations_with_replacement(range(1, 32), 3)))
    if args.all_five:
        check(5, 1, combinations_with_replacement(range(1, 31), 4), other=True)


if __name__ == "__main__":
    main()
