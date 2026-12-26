"""Independent incidence checks for r=3..11, plus all-target BFS for r=3..7."""
from collections import Counter, deque
from itertools import combinations
from math import comb


def rows(r):
    if r in (3, 4):
        return r, [{i, (i+1) % r} for i in range(r)], [i % 2 for i in range(r)]
    if r in (5, 6):
        fano = [{i, (i+1) % 7, (i+3) % 7} for i in range(r)]
        if r == 5:
            fano = [set(range(7))-line for line in fano]
        return 7, fano, [int(i >= 3) for i in range(r)]
    if r == 7:
        left = [{(i-1) % 4, i, i+4} for i in range(4)]
        right = [{i, 4+(i+2) % 4, 4+(i+3) % 4} for i in range(3)]
        return 8, left+right, [0]*4+[1]*3
    if r == 8:
        points = list(combinations(range(1, 6), 2))
        pairs = [(1, 5), (2, 5), (3, 5), (4, 5),
                 (1, 4), (2, 3), (2, 4), (3, 4)]
        cover = [{j for j, p in enumerate(points) if p == q or set(p).isdisjoint(q)}
                 for q in pairs]
        return 10, cover, [0]*4+[1]*4
    if r in (9, 10):
        cover = [{(i+j) % (r+2) for j in (0, 1, 2, 5)} for i in range(r)]
        colors = [int(i >= 5) if r == 9 else i % 2 for i in range(r)]
        return r+2, cover, colors
    assert r == 11
    cover = [{(i+j) % 13 for j in (0, 1, 3, 9)} | {13} for i in range(r)]
    return 14, cover, [int(i >= 5) for i in range(r)]


def check(r, k):
    z, outer, colors = rows(r)
    n = r+z+2
    assert n == 2*r+k
    edges = {(n-2, n-1)}
    for i, neighbors in enumerate(outer):
        assert len(neighbors) == k and neighbors <= set(range(z))
        edges.add((i, n-2+colors[i]))
        edges.update((i, r+j) for j in neighbors)
    assert len(edges) == r*(k+1)+1
    adjacent = [[] for _ in range(n)]
    for i, j in edges:
        adjacent[i].append(j)
        adjacent[j].append(i)
    for i in range(r):
        seen = {i}
        for _ in range(3):
            seen = seen | {v for u in seen for v in adjacent[u]}
        assert set(range(r, n)) <= seen
    minimum, single = [], []
    for a in range(1, r+1):
        sizes, one_color = [], []
        lower = a+k-2+min(a, (r-a+1)//2)
        for roots in combinations(range(r), a):
            u = len(set().union(*(outer[i] for i in roots)))
            sizes.append(u)
            mono = len({colors[i] for i in roots}) == 1
            if mono:
                one_color.append(u)
            adjustment = int(mono and (r-a) % 2 == 0 and 2*a > r-a)
            assert u >= lower+adjustment, (r, roots, u, lower+adjustment)
        minimum.append(min(sizes))
        if one_color:
            single.append(min(one_color))
    print("r", r, "n", n, "edges", len(edges), "minima", minimum, "mono", single)
    if r > 7:
        return
    start = frozenset(range(r))
    todo = deque([start])
    dist = {start: 0}
    while todo:
        now = todo.popleft()
        for i in now:
            for j in adjacent[i]:
                if j in now:
                    continue
                nxt = (now-{i}) | {j}
                if nxt not in dist:
                    dist[nxt] = dist[now]+1
                    todo.append(nxt)
    assert len(dist) == comb(n, r)
    assert all(dist[frozenset(t)] <= r for t in combinations(range(n), r))
    assert max(dist.values()) == r
    hist = Counter(dist.values())
    print("r", r, "n", n, "edges", len(edges), "targets", len(dist),
          "depth counts", tuple(hist[i] for i in range(r+1)))


if __name__ == "__main__":
    for r, k in ((3, 2), (4, 2), (5, 4), (6, 3), (7, 3),
                 (8, 4), (9, 4), (10, 4), (11, 5)):
        check(r, k)
