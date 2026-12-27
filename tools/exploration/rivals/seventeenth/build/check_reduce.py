"""Small, standalone coefficient checks for REDUCE.md. No data files needed."""
from collections import Counter
from itertools import combinations, combinations_with_replacement


def norm(v):
    """A coefficient and its opposite name one logical value."""
    v = tuple(x % 65536 for x in v)
    return min(v, tuple((-x) % 65536 for x in v))


def units(n):
    return {tuple(int(i == j) for i in range(n)) for j in range(n)}


def sums(a, b):
    return {norm(x + s*y for x, y in zip(a, b)) for s in (1, -1)}


def peel(rows, n):
    """Return exact additive charge and residual nontrivial signed forms."""
    cost = 0
    while True:
        rows = sorted({norm(row) for row in rows} - units(n) - {(0,)*n})
        if not rows:
            return cost, [], 0
        seen = set()
        for j, col in enumerate(zip(*rows)):
            key = norm(col)
            nz = [x for x in col if x]
            if not nz:
                break
            if key in seen or len(nz) == 1 and nz[0] in (1, 65535):
                cost += 1
                break
            seen.add(key)
        else:
            return cost, rows, n
        rows = [r[:j] + r[j+1:] for r in rows]
        n -= 1


def all_sums(values):
    return {w for x, y in combinations_with_replacement(values, 2)
            for w in sums(x, y)}


def closure(values, goals):
    while True:
        new = (goals - values) & all_sums(values)
        if not new:
            return values
        values = values | new


def lower_bound(rows, n):
    """Exact if the residual cost is t or t+1. Otherwise return a lower bound."""
    cost, rows, n = peel(rows, n)
    goals = set(rows)
    cost += len(goals)
    reached = closure(units(n), goals)
    left = goals - reached
    if not left:
        return cost, True
    joins = {v for t in left for w in reached for v in sums(t, w)}
    for z in all_sums(reached) - reached - goals - {(0,)*n}:
        if z not in joins and norm(2*x for x in z) not in left:
            continue
        if goals <= closure(reached | {z}, goals):
            return cost + 1, True
    return cost + 2, False


def small_checks():
    for masks, n, expect in [
        ((3, 5, 6), 3, (3, True)),             # ab, ac, bc
        ((7, 11, 12, 5), 4, (5, True)),        # abc, abd, cd, ac
        ((7, 11, 13, 14), 4, (6, False)),      # all triples on four letters
        ((3, 5), 3, (2, True)),                # ab, ac
    ]:
        rows = [tuple((x >> j) & 1 for j in range(n)) for x in masks]
        assert lower_bound(rows, n) == expect
        assert lower_bound(list(zip(*rows)), len(rows))[0] == expect[0]+len(rows)-n
    assert lower_bound([(1, -1, 0), (1, -1, 1)], 3) == (2, True)
    assert lower_bound([(3,)], 1) == (2, True)  # 2a, 3a
    assert lower_bound([(4,)], 1) == (2, True)  # second addition must double


def fixture(blocks):
    rows = []
    k = 1 + 14*blocks
    for t in range(blocks):
        j = 1 + 14*t
        for i, word in enumerate(("abc", "abd", "ace", "bdf")):
            for u in range(2):
                rows.append({j + ord(c) - ord("a") for c in word}
                            | {j + 6 + 2*i + u})
    counts = Counter(x for row in rows for x in row)
    for x in range(1, k):
        rows += [{x} for _ in range(9-counts[x])]
    assert len(rows) == 102*blocks
    cols = [set() for _ in range(k)]
    for i, row in enumerate(rows):
        for x in row:
            cols[x].add(i)
    assert not cols[0] and all(len(s) == 9 for s in cols[1:])
    for a, b in combinations(cols[1:], 2):
        d = len(a ^ b)
        assert min(d, len(rows)-d) > 9   # unique signed star; Prim in ID order
    return k, rows


def oracle(blocks):
    k, rows = fixture(blocks)
    words = [set(row) for row in rows]
    meaning = {i: frozenset({i}) for i in range(1, k)}
    internal = set()
    # RecutTwo ties use logical names. Physical reuse is unnecessary here.
    while max(map(len, words)) > 2:
        active, total = Counter(), Counter()
        for row in words:
            for edge in combinations(sorted(row), 2):
                total[edge] += 1
                if len(row) > 2:
                    active[edge] += 1
        pair = min(active, key=lambda e: (-active[e], -total[e], e))
        x, y = pair
        new = 256 + len(internal)
        assert meaning[x].isdisjoint(meaning[y])
        z = meaning[x] | meaning[y]
        assert z not in internal
        meaning[new] = z
        internal.add(z)
        for row in words:
            if x in row and y in row:
                row.difference_update(pair)
                row.add(new)
    assert k-1 + len(internal) <= 254
    final = {meaning[t] for row in words for t in row}
    assert len(final) == 18*blocks
    for original, word in zip(rows, words):
        assert sorted(original) == sorted(x for t in word for x in meaning[t])
    better = set()
    for i in range(blocks):
        start = 1 + 14*i
        local = {s: frozenset(start + ord(c) - ord('a') for c in s)
                 for s in ("ab", "ac", "bd", "abc", "abd", "ace", "bdf")}
        assert set(local.values()) <= internal
        made = {chr(97+j): frozenset({start+j}) for j in range(6)}
        for out, a, b in (("ac", "a", "c"), ("bd", "b", "d"),
                          ("abc", "ac", "b"), ("abd", "bd", "a"),
                          ("ace", "ac", "e"), ("bdf", "bd", "f")):
            assert made[a].isdisjoint(made[b])
            made[out] = made[a] | made[b]
            assert made[out] == local[out]
            better.add(made[out])
    assert len(internal) == 7*blocks and len(better) == 6*blocks
    assert all(len(x) == 1 or x in better for x in final)
    if blocks == 1:
        target = [tuple(int(j in x) for j in range(k)) for x in final]
        assert lower_bound(target, k) == (6, True)
    print(f"k={k} m={len(rows)} fixed={len(final)} adds={len(internal)}->{len(better)}")


if __name__ == "__main__":
    small_checks()
    oracle(1)
    oracle(9)
