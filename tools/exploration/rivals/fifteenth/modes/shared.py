"""Explicit graphs for all r-subsets.  No graph search or dependencies."""
from collections import Counter, deque
from math import comb


def interval(start, size, length):
    return {(start+j) % length for j in range(size)}


def build(r, style, extra=0):
    """Return n and a list of edges. The seed is the first r vertices.

    The ordinary outsiders are r,...,n-3. The shared edge is (n-2,n-1).
    """
    assert r >= 2 and extra >= 0
    if style == "private":
        z = r*(r-2)
        rows = [set(range(z)) - set(range(i*(r-2), (i+1)*(r-2))) for i in range(r)]
        colors = [i % 2 for i in range(r)]
        if r == 3:
            # The minimum version also works here since every two rows intersect.
            assert z == 3
    elif style == "circle":
        z = 2*r
        rows = [interval(2*i, r+2, z) for i in range(r)]
        colors = [i % 2 for i in range(r)]
    elif style == "short":
        m, e = divmod(r-2, 2)
        assert m >= 4+e
        size = 2*m+e
        leaves = set(range(size, size+m+1))
        z = size+m+1
        rows = [interval(i, m, size) | {size+(m if i == 2*m else i % m)}
                for i in range(size)]
        rows += [(leaves-{size}) | {2*m-1}, (leaves-{size+1}) | {m-1}]
        colors = [int(i >= m) for i in range(size)] + [0, 1]
    else:
        raise ValueError(style)
    n = z+extra+2+r
    assert len(rows) == len(colors) == r
    edges = [(n-2, n-1)]
    for i, row in enumerate(rows):
        assert len(row) == z-(r-2) and row <= set(range(z))
        edges.extend((i, r+j) for j in sorted(row))
        edges.extend((i, r+j) for j in range(z, z+extra))
        edges.append((i, n-2+colors[i]))
    assert len(edges) == len(set(edges)) == r*(n-2*r+1)+1
    return n, edges


def check_criterion(r, n, edges):
    """Check distances and the two matching-deficit bounds via the subset test."""
    adjacency = [set() for _ in range(n)]
    for u, v in edges:
        adjacency[u].add(v)
        adjacency[v].add(u)
    cover = []
    for i in range(r):
        step1 = adjacency[i]
        step2 = step1.union(*(adjacency[j] for j in step1))
        step3 = step2.union(*(adjacency[j] for j in step2))
        assert {n-2, n-1} <= step2 and set(range(r, n-2)) <= step3
        cover.append(sum(1 << (j-r) for j in step1))
    z = n-r-2
    normal = (1 << z)-1
    neighbors = [0] * (1 << r)
    for bits in range(1, 1 << r):
        low = bits & -bits
        neighbors[bits] = neighbors[bits ^ low] | cover[low.bit_length()-1]
        a = bits.bit_count()
        c = z-(neighbors[bits] & normal).bit_count()
        mono = int((neighbors[bits] >> z).bit_count() == 1)
        assert c <= max(r-2*a, (r-a-mono)//2), (bits, a, c, mono)


def small_bfs(r, n, edges):
    """Cross-check all target subsets on small cases, independently of the proof."""
    assert comb(n, r) <= 5000
    flips = [(1 << i) | (1 << j) for i, j in edges]
    start = (1 << r)-1
    queue = deque([start])
    depth = {start: 0}
    while queue:
        current = queue.popleft()
        for flip in flips:
            nxt = current ^ flip
            if nxt.bit_count() == r and nxt not in depth:
                depth[nxt] = depth[current]+1
                queue.append(nxt)
    assert len(depth) == comb(n, r) and max(depth.values()) == r
    levels = Counter(depth.values())
    return tuple(levels[i] for i in range(r+1))


def check():
    cases = ([(r, "private", 0) for r in range(2, 9)] +
             [(r, "circle", 0) for r in range(3, 10)] +
             [(r, "short", 0) for r in (10, 12, 13, 14, 15, 16)] +
             [(2, "private", 3), (4, "private", 2), (13, "short", 2)])
    for r, style, extra in cases:
        n, edges = build(r, style, extra)
        check_criterion(r, n, edges)
        hist = small_bfs(r, n, edges) if comb(n, r) <= 5000 else ()
        print(style, "r", r, "n", n, "edges", len(edges), "depths", hist)


if __name__ == "__main__":
    check()
