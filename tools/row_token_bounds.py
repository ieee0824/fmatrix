"""Check bounds on the count of reusable column differences by direct token moves."""
from collections import Counter, deque
from itertools import combinations
from math import comb
from argparse import ArgumentParser


def lower(n, r, ell):
    """All targets. Depth at most 2*r-ell with any intermediate r-subset."""
    assert 1 <= ell <= r and n >= 2*r
    if ell == 1:
        return n-1
    if ell == r:
        return max(n-1, r*(n-2*r+1)+1)
    return max(n-1, ell*(n-r)-(r-1)*comb(r, ell-1)+(r*(r-ell+1)+1)//2)


def almost_regular(n, d):
    """Minimum-degree d on n vertices with ceil(nd/2) edges."""
    assert 1 <= d < n
    pairs = {tuple(sorted((i, (i+j) % n))) for i in range(n) for j in range(1, 1+d//2)}
    if d % 2:
        for i in range((n+1)//2):
            pairs.add((i, i+n//2))
    degrees = Counter(x for p in pairs for x in p)
    assert min(degrees[i] for i in range(n)) >= d and len(pairs) == (n*d+1)//2
    return pairs


def design(n, r, ell):
    j = ell-1
    assert 2 <= ell < r and n-r >= (r-1)*comb(r, j)
    pairs = almost_regular(r, r-j)
    cursor = r
    for group in combinations(range(r), j):
        for _ in range(r-1):
            pairs.update((x, cursor) for x in group)
            cursor += 1
    for v in range(cursor, n):
        pairs.update((x, v) for x in range(ell))
    assert len(pairs) == lower(n, r, ell)
    return pairs


def adjacency(n, pairs):
    g = [0]*n
    for u, v in pairs:
        assert 0 <= u < v < n and not g[u] >> v & 1
        g[u] |= 1 << v
        g[v] |= 1 << u
    return g


def depth_counts(g, r):
    start = (1 << r)-1
    reached = {start}
    queue = deque([start])
    counts = []
    while queue:
        counts.append(len(queue))
        for _ in range(len(queue)):
            x = queue.popleft()
            src = x
            while src:
                u = src & -src
                dst = g[u.bit_length()-1] & ~x
                while dst:
                    v = dst & -dst
                    y = x ^ u ^ v
                    if y not in reached:
                        reached.add(y)
                        queue.append(y)
                    dst ^= v
                src ^= u
    return counts


def check_designs():
    for n in range(2, 65):
        for d in range(1, n):
            almost_regular(n, d)
    for r in range(2, 7):
        for n in (2*r, 3*r-1):
            g = adjacency(n, {(0, v) for v in range(1, n)})
            counts = depth_counts(g, r)
            assert len(counts) == 2*r and sum(counts) == comb(n, r)
    for r, ell, n in ((3, 2, 9), (3, 2, 22), (4, 2, 16), (4, 3, 22), (5, 2, 25)):
        pairs = design(n, r, ell)
        counts = depth_counts(adjacency(n, pairs), r)
        assert len(counts)-1 == 2*r-ell and sum(counts) == comb(n, r)
        print("all targets", n, r, "edges", len(pairs), "depth counts", counts)


def exhaustive(max_n):
    for n in range(4, max_n+1):
        pairs = list(combinations(range(n), 2))
        for r in range(2, 1+n//2):
            checked = 0
            optimum = [len(pairs)+1]*(r+1)
            for p in range(n-1, len(pairs)+1):
                for edges in combinations(pairs, p):
                    counts = depth_counts(adjacency(n, edges), r)
                    if sum(counts) != comb(n, r):
                        continue
                    checked += 1
                    for ell in range(1, 1+min(r, 2*r+1-len(counts))):
                        assert p >= lower(n, r, ell), (n, r, p, ell, edges)
                        optimum[ell] = min(optimum[ell], p)
            print("exhaustive", n, r, "connected", checked, "minima", optimum[1:])


if __name__ == "__main__":
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--exhaustive", action="store_true")
    args = parser.parse_args()
    check_designs()
    if args.exhaustive:
        exhaustive(6)
