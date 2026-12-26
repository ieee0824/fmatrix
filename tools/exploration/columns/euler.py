"""Check the distance-one characterization, sorting lemma, and folding construction.

No dependencies. Int masks encode sets of rows, one mask per matrix column.
"""
from collections import Counter, defaultdict
from itertools import combinations, combinations_with_replacement, permutations, product


def splits(x):
    """List unordered disjoint bipartitions, including the empty set."""
    a = x
    while True:
        b = a ^ x
        if a <= b:
            yield a, b
        if not a:
            return
        a = (a - 1) & x


def circuits(edges):
    """Return a list of Euler circuits, expressed as indices of the input edges."""
    adjacency = defaultdict(list)
    for j, (x, y) in enumerate(edges):
        adjacency[x].append((y, j))
        adjacency[y].append((x, j))
    if any(len(a) % 2 for a in adjacency.values()):
        return None
    seen = set()
    result = []
    for start in adjacency:
        tour = []
        stack = [(start, None)]
        while stack:
            v, j = stack[-1]
            if adjacency[v]:
                w, k = adjacency[v].pop()
                if k not in seen:
                    seen.add(k)
                    stack.append((w, k))
            else:
                stack.pop()
                if j is not None:
                    tour.append(j)
        if tour:
            result.append(tour[::-1])
    assert len(seen) == len(edges)
    return result


def order_from_circuits(tours):
    """Map consecutive tour edges to positions 0,2,..., largest odd, ...,3,1."""
    folded = []
    for tour in tours:
        size = len(tour)
        p = list(range(0, size, 2)) + list(range(1, size, 2))[::-1]
        local = [None] * size
        for pos, col in zip(p, tour):
            local[pos] = col
        folded.extend(local)
    return folded


def gaps(cols, bit):
    pos = [i for i, x in enumerate(cols) if x & bit]
    assert len(pos) % 2 == 0
    return [(j - i) % len(cols) for i, j in zip(pos, pos[1:] + pos[:1])]


def cyclic_distance_one(cols, rows):
    """Directly find the fewest used adjacencies in this order."""
    options = []
    for i in range(rows):
        pos = [j for j, x in enumerate(cols) if x & (1 << i)]
        if not pos:
            continue
        choices = []
        for s in (0, 1):
            y = pos[s:] + pos[:s]
            if all((b - a) % len(cols) == 1 for a, b in zip(y[::2], y[1::2])):
                choices.append(set(y[::2]))
        if not choices:
            return None
        options.append(choices)
    return min(len(set().union(*opt)) for opt in product(*options))


def check():
    counts = Counter()
    for m, n in [(2, 3), (2, 4), (2, 5), (2, 6), (3, 3), (3, 4), (3, 5), (3, 6)]:
        for cols in combinations_with_replacement(range(1 << m), n):
            if any(sum(x >> i & 1 for x in cols) % 2 for i in range(m)):
                continue
            counts['matrices'] += 1
            costs = [cyclic_distance_one(perm, m) for perm in set(permutations(cols))]
            best = min((x for x in costs if x is not None), default=None)
            via_splits = None
            for edges in product(*(splits(x) for x in cols)):
                tours = circuits(edges)
                if tours is None:
                    continue
                counts['even_splits'] += 1
                folded = [cols[j] for j in order_from_circuits(tours)]
                assert all(max(gaps(folded, 1 << i)[::2], default=0) <= 2 for i in range(m))
                if len(tours) == 1:
                    cost = n - sum(int(a == 0) + int(b == 0) for a, b in edges) // 2
                    via_splits = cost if via_splits is None else min(via_splits, cost)
                else:
                    counts['disconnected_splits'] += 1
            assert best == via_splits, (cols, best, via_splits)
            counts['circle_one'] += int(best is not None)
    # Each triangle demands its own cycle. Neither can sit in a six-cycle.
    cols = (3, 6, 5, 24, 48, 40)
    assert all(cyclic_distance_one(p, 6) is None for p in permutations(cols))
    tours = circuits([(1, 2), (2, 4), (4, 1), (8, 16), (16, 32), (32, 8)])
    assert len(tours) == 2
    folded = [cols[j] for j in order_from_circuits(tours)]
    assert all(max(gaps(folded, 1 << i)[::2]) <= 2 for i in range(6))
    print(dict(counts), 'two-triangles=ok')


if __name__ == '__main__':
    check()
