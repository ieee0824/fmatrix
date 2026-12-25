"""Small independent checks for the free-order reference bounds, no solver needed."""
from collections import Counter
from itertools import combinations
from random import Random


def require(test, data):
    if not test:
        raise ValueError(data)


def optimum(rows):
    # Reference with the actual reset and symmetric-difference costs.
    n = len(rows)
    cost = [[len(a ^ b) for b in rows] for a in rows]
    dp = {(1 << i, i): len(s) for i, s in enumerate(rows)}
    for mask in range(1, 1 << n):
        for i in range(n):
            bit = 1 << i
            if mask & bit and mask != bit:
                dp[mask, i] = min(dp[mask-bit, j] + min(len(rows[i]), cost[j][i])
                                  for j in range(n) if mask-bit & (1 << j))
    return min(dp[(1 << n)-1, i] for i in range(n))


def selections(rows, small):
    # Enumerate all simple admissible subgraphs, independent of any matching package.
    d = [len(r) for r in rows]
    n = len(rows)
    edges = [(i, j) for i, j in combinations(range(n), 2)
             if 2 * len(rows[i] & rows[j]) > min(d[i], d[j])]
    adj = [[] for _ in rows]

    def allowed(i, j):
        if len(adj[i]) == 2:
            return False
        if not adj[i] or not small:
            return True
        if d[i] not in (2, 3):
            return False
        if d[i] == 3:
            return True
        other = d[adj[i][0]]
        return not (other == d[j] == 1 or min(other, d[j]) >= 4)

    def visit(k):
        if k == len(edges):
            yield adj
            return
        yield from visit(k + 1)
        i, j = edges[k]
        if allowed(i, j) and allowed(j, i):
            adj[i].append(j)
            adj[j].append(i)
            yield from visit(k + 1)
            adj[i].pop()
            adj[j].pop()
    yield from visit(0)


def components(adj):
    seen = set()
    for i in sorted(range(len(adj)), key=lambda v: len(adj[v])):
        if i in seen:
            continue
        cycle = len(adj[i]) == 2
        path = []
        while i is not None:
            path.append(i)
            seen.add(i)
            i = next((j for j in adj[i] if j not in seen), None)
        yield cycle, path


def walk(rows, path):
    return len(rows[path[0]]) + sum(len(rows[i] ^ rows[j]) for i, j in zip(path, path[1:]))


def orient(rows, adj, cycle, p):
    """Return relaxed cost and a realized cost for the small-intersection proof."""
    d = [len(r) for r in rows]

    def reward(i):
        if not adj[i] or d[i] == 1:
            return 0
        return len(adj[i]) if d[i] == 2 else 1

    low = sum(d[i] - reward(i) for i in p)
    if len(p) == 1:
        return low, d[p[0]]
    if cycle:
        j = next(k for k, i in enumerate(p) if d[i] == 3)
        return low, walk(rows, p[j+1:]+p[:j+1])
    a, b = d[p[0]], d[p[-1]]
    if a == b == 1:
        return low, 1 + walk(rows, p[:-1])
    if min(a, b) >= 4:
        return low, a + walk(rows, p[1:])
    if b == 1 or a >= 4 or (b == 2 and a == 3):
        p.reverse()
    return low, walk(rows, p)


def separated(rows, adj, cycle, p):
    """Recover the relaxed cost from slot prices, charge the actual cut separately."""
    h = min(map(len, rows))
    twice = sum(2*len(rows[i]) + (h if adj[i] else 0)
                + (2*len(rows[i])-h if len(adj[i]) == 2 else 0)
                - 2*sum(len(rows[i] & rows[j]) for j in adj[i]) for i in p)
    require(twice % 2 == 0, (rows, adj))
    if len(p) == 1 or cycle:
        return twice//2, walk(rows, p)
    return twice//2, min(walk(rows, p), len(rows[p[0]]) + walk(rows, p[1:]))


def compare(rows, small):
    evaluate = orient if small else separated
    denom = 4 if small else 3
    low, worst = sum(map(len, rows)) + 1, 0
    graphs = 0
    for adj in selections(rows, small):
        graphs += 1
        bound = actual = 0
        for cycle, p in components(adj):
            x, y = evaluate(rows, adj, cycle, p)
            require(denom*y <= (denom+1)*x, (rows, adj, x, y))
            bound += x
            actual += y
        if bound < low:
            low, worst = bound, actual
        elif bound == low:
            worst = max(worst, actual)
    exact = optimum(rows)
    require(low <= exact <= worst and denom*worst <= (denom+1)*exact, (rows, low, exact, worst))
    if max(map(len, rows)) <= 2:
        require(low == exact == worst, rows)
    return low, exact, worst, graphs


def triangles(n):
    result = []
    for t in range(n):
        core = {2*t+1, 2*t+2, 2*t+3}
        result.extend(core | {j} for j in (2*t, -t-1, 2*t+4))
    return result


def subdivision(graph):
    # The rows must recover the expanded cubic graph, not just its vertex degrees.
    require(all(len(v) == 3 for v in graph), graph)
    edges = [(u, v) for u, ns in enumerate(graph) for v in ns]
    rows = [{2*u, 2*u+1, 2*v+int(min(graph[v]) != u)} for u, v in edges]
    require(len(set(map(frozenset, rows))) == len(rows), graph)
    for i, j in combinations(range(len(rows)), 2):
        u, v = edges[i]
        a, b = edges[j]
        expected = (u == a or (u, v) == (b, a))
        require((len(rows[i] & rows[j]) == 2) == expected, (i, j, graph))
    supports = {tuple(i for i, r in enumerate(rows) if h in r) for h in range(2*len(graph))}
    require(Counter(map(len, supports)) == {4: len(graph), 5: len(graph)}, graph)
    return rows


def main():
    choices = [set(s) for d in range(1, 5) for s in combinations(range(4), d)]
    counts = Counter()
    for n in range(1, 6):
        for rows in combinations(choices, n):
            common = max((len(x & y) for x, y in combinations(rows, 2)), default=0)
            if common <= 2:
                counts["overlap<=2"] += 1
                counts["graphs"] += compare(rows, True)[-1]
                counts["length<=2"] += max(map(len, rows)) <= 2
            if 4*common <= 3*min(map(len, rows)):
                counts["separated"] += 1
                counts["graphs"] += compare(rows, False)[-1]
    rng = Random(20261226)
    for small in (True, False):
        for _ in range(120):
            rows = []
            while len(rows) < 6:
                r = set(rng.sample(range(12), rng.randint(1 if small else 4, 6)))
                if r not in rows and all(len(r & z) <= (2 if small else 3) for z in rows):
                    rows.append(r)
            counts["graphs"] += compare(rows, small)[-1]
            counts["random"] += 1
    tight = [{2}, {3}, {1, 2}, {1, 3}, {1, 2, 3}, {1, 3, 4}, {3, 4, 5}]
    require(compare(tight, True)[:3] == (8, 8, 10), tight)
    for k in (1, 2, 3):
        r = triangles(k)
        require(max(len(x & y) for x, y in combinations(r, 2)) == 3, r)
        require(compare(r, False)[:3] == (6*k, 6*k+2, 8*k), r)
    # K4 is small enough to optimize the entire 12-row image, the cube is planar bipartite.
    k4 = subdivision([set(range(4))-{i} for i in range(4)])
    require(optimum(k4) == 2*len(k4)+1, k4)
    subdivision([{i ^ b for b in (1, 2, 4)} for i in range(8)])
    print(dict(counts))
    print("5/4 tie, triangle chains, K4 and cube checks passed")


if __name__ == "__main__":
    main()
