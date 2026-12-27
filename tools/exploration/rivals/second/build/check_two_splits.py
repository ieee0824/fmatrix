"""Finite checks for the two-split theorem. Standard library only."""
from collections import Counter
from fractions import Fraction as F
from itertools import combinations, product

V = tuple(range(6))
ALL_EDGES = tuple(combinations(V, 2))
ALL = (1 << 6) - 1


def components(adj, mask):
    count = 0
    while mask:
        count += 1
        front = mask & -mask
        while front:
            bit = front & -front
            front ^= bit
            mask &= ~bit
            front |= adj[bit.bit_length() - 1] & mask
    return count


def possible(neighbors, marked, splits, sizes):
    """Only rejects necessary obstructions, so a survivor need not be feasible."""
    cap = [21] * 6
    for v, k in zip(splits, sizes):
        cap[v] = k
    for u in marked:
        remote = [v for v in V if v != u and v not in neighbors[u]]
        for v, w in combinations(remote, 2):
            if w not in neighbors[v] and (max(cap[v], cap[w]) >= 13 or
                                          min(cap[v], cap[w]) >= 7):
                return False  # two isolated points, with (1,13) or (7,7)
        for v in marked:
            if v not in remote:
                continue
            if any(cap[w] >= 12 for w in remote if w != v):
                return False  # (2,2,12)
            if (any(neighbors[w] == {u} and cap[w] >= 6 for w in V) and
                    any(neighbors[w] == {v} and cap[w] >= 6 for w in V)):
                return False  # (2,2,6,6)
    return True


def check_graphs():
    counts = Counter()
    for e in (5, 6, 7, 8):
        for edges in combinations(ALL_EDGES, e):
            adj = [0] * 6
            for u, v in edges:
                adj[u] |= 1 << v
                adj[v] |= 1 << u
            if components(adj, ALL) != 1:
                continue
            if any(components(adj, ALL ^ (1 << v)) > 2 for v in V):
                continue
            counts[e] += 1
            degree = [bin(mask).count("1") for mask in adj]
            assert max(degree) <= e - 3
            L = 22 * sum(max(0, d - 3) for d in degree)
            assert L <= {5: 0, 6: 0, 7: 44, 8: 88}[e]
            if e not in (6, 7):
                continue
            neighbors = [{w for w in V if adj[v] & (1 << w)} for v in V]
            candidates = [v for v in V if degree[v] >= 3]
            limit = {6: 2, 7: 4}[e]
            for marked_count in range(limit, len(candidates) + 1):
                for marked in combinations(candidates, marked_count):
                    for splits in ALL_EDGES:
                        if not possible(neighbors, marked, splits, (2, 2)):
                            continue
                        counts[(e, "exception candidates")] += 1
                        assert marked_count == limit
                        assert set(marked).isdisjoint(splits)
                        assert all(degree[v] == 1 for v in splits)
                        # All exclusions are monotone in capacities. The three
                        # minima below cover k>=13 or l>=13 or min(k,l)>=7.
                        for sizes in ((13, 2), (2, 13), (7, 7)):
                            assert not possible(neighbors, marked, splits, sizes)
    assert counts[5] == 360
    assert counts[(6, "exception candidates")] > 0
    assert counts[(7, "exception candidates")] > 0
    print("labelled graph checks", dict(counts))


def check_costs():
    checks = 0
    for a, b in product((21, 22), repeat=2):
        for x, y in product(range(2, a - 1), range(2, b - 1)):
            p, q = F(x, a), F(y, b)
            m = x * (a - x) + y * (b - y)
            same_x = x * (x - 1) // 2
            same_y = y * (y - 1) // 2
            assert m + same_x + same_y < 100 + 441 * (p + q - p * q)
            assert m < 100 + 441 * (p + q - 2 * p * q)
            assert x * (a - x) < 441 * min(p, 1 - p)
            # Two paths in the first row. A1 marked or unmarked, respectively.
            assert x * (a - x) + same_x < p * (420 + 42 * (a == 22))
            if a == 22 and x == 2:
                J, K = b * b // 4 - 100, 21 * (b == 22)
                assert x * (a - x) < p * (462 - 2 * J + K)
            else:
                assert x * (a - x) < 420 * p
            # Three paths and a fourth graph with seven edges.
            if a == b == 21:
                t = x + y
                vectors = ((t, t, 21 - x, 21 - y),
                           (y, t, 21 - y, 21), (x, t, 21 - x, 21))
                extra = min(sum(sorted(row)[:2]) for row in vectors)
            else:
                extra = 21 * ((a == 22) + (b == 22)) * (1 + p * q)
            assert m < 100 + 882 * p * q + extra
            checks += 1
    for k, l in product(range(2, 13), repeat=2):
        assert F(397 * k * l, 441) - k * (k - 1) // 2 - l * (l - 1) // 2 < 14
    assert F(397 * 6, 21) < 210
    print("size assignments checked", checks)


if __name__ == "__main__":
    check_graphs()
    check_costs()
