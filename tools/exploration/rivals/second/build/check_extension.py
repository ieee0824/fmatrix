"""Independent checks for the all-path extension, including 5-point groups."""
from functools import lru_cache
from itertools import combinations, product
from math import comb

def count_cover(counts, edges):
    """Within each type all triples and all pairs, between types only edges."""
    @lru_cache(None)
    def best(r):
        if not any(r):
            return 0
        i = next(i for i, n in enumerate(r) if n)
        options = []
        for length in (1, 2, 3):
            if r[i] >= length:
                a = list(r)
                a[i] -= length
                options.append(best(tuple(a)))
        for j in range(i + 1, len(r)):
            if r[j] and (i, j) in edges:
                a = list(r)
                a[i] -= 1
                a[j] -= 1
                options.append(best(tuple(a)))
        return 1 + min(options)
    return best(tuple(counts))

def path_test(edges):
    if len(edges) != 5:
        return False
    reached = {0}
    for _ in range(5):
        reached |= {v for e in edges if reached.intersection(e) for v in e}
    return len(reached) == 6 and max(sum(i in e for e in edges)
                                      for i in range(6)) <= 2

def inspect_switches():
    # Base path 0-1-2-3-4-5, duplicate one interior vertex i as vertex 6.
    base = {(i, i + 1) for i in range(5)}
    assert count_cover((2, 4, 5, 5), set()) <= 7  # here the first pair exists
    assert count_cover((1, 1, 4, 5, 5), set()) == 8  # missing pair
    for i in range(1, 5):
        left = {0, i - 1}
        right = {i + 1, 5}
        ok = []
        for a, b in product(left, right):
            extra = {(a, 6), (b, 6)}
            # The chosen A vertices (i and 6) appear only once, so triples
            # across those two types cannot occur in any of these witnesses.
            failures = []
            free = [v for v in range(6) if v not in (i - 1, i, i + 1)]
            for short in free:
                r = [0] * 7
                r[i] = r[6] = 1
                for v in free:
                    r[v] = 4 if v == short else 5
                assert sum(r) == 16 and max(r) <= 5
                if count_cover(r, base | extra) > 7:
                    failures.append(r)
            if not failures:
                ok.append((a, b))
        assert ok == [(0, 5)], (i, ok)
    # Both marked pairs force the two new interior types to attach to both
    # previous endpoints. Changing both cannot produce a new six-vertex path.
    for i, j in combinations(range(1, 5), 2):
        fixed = {e for e in base if i not in e and j not in e}
        switched = fixed | {(0, i), (i, 5), (0, j), (j, 5)}
        assert not path_test(switched)
        assert not path_test(switched | {(i, j)})
    print("5-point witnesses and path switches checked")

def inspect_costs():
    for c in range(-16, 83):
        q = c * (c - 1) * (c + 64) // 6
        assert comb(22 + c, 3) == 1540 + 231 * c + q
        for d in (1, 2):
            assert q - d * c * (c - 1) // 2 + (21*d - 31)*c >= min(0, 21*d - 31)
    count = 0
    # The two nontrivial components, if present, have two endpoint choices each.
    # u, v give the number choosing the more expensive endpoint on each side.
    for a in range(5, 104):
        for u, v in product(range(1, a), repeat=2):
            h = min(u, a-u, v, a-v)
            assert h <= u and h <= v
            assert h * (a-h) == min(u * (a-u), v * (a-v))
            count += 1
    print("cost inequalities and endpoint allocations checked", count)

if __name__ == "__main__":
    inspect_switches()
    inspect_costs()
