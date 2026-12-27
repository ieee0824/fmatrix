"""Verify worst-case target distances by integral potentials on the initial roots."""
from argparse import ArgumentParser
from itertools import combinations, product
from math import comb

from row_token_bounds import adjacency, depth_counts, design, lower


def layers(g, i):
    a = 1 << i
    balls = [0, a]
    while a.bit_count() < len(g):
        x = a ^ balls[-2]
        while x:
            bit = x & -x
            a |= g[bit.bit_length()-1]
            x ^= bit
        assert a != balls[-1], "disconnected"
        balls.append(a)
    return balls


def farthest(g, r):
    # Only potential values at occupied roots are variables. Extend
    # by u(v)=min_i [u(i)+dist(i,v)]. For integral t, u(v)<t iff v
    # lies in the union of r open balls of radii t-u(i).
    reach = [layers(g, i) for i in range(r)]
    root_levels = max(next(k for k, ball in enumerate(row) if ball & ((1 << r)-1) == (1 << r)-1)
                      for row in reach)
    stop = max(map(len, reach))
    level = [[row[min(len(row)-1, max(0, j))] for j in range(-root_levels, stop+1)] for row in reach]
    count, best = 0, -1
    for p in product(range(root_levels), repeat=r):
        if min(p):
            continue
        high = [0]*root_levels
        for i, value in enumerate(p):
            for a in range(value):
                high[a] |= 1 << i
        if any(reach[i][min(len(reach[i])-1, a-v+1)] & high[a]
               for i, v in enumerate(p) for a in range(v, root_levels-1)):
            continue
        count += 1
        score = -sum(p)
        for t in range(1, stop):
            mask = 0
            for i, v in enumerate(p):
                mask |= level[i][root_levels+t-v]
            remaining = len(g)-mask.bit_count()
            if not remaining:
                break
            score += min(r, remaining)
        if score > best:
            best = score
            witness = p
    # Return a real target for a separate matching computation.
    order = sorted(range(len(g)), key=lambda x: min(witness[i]+next(
        j-1 for j, mask in enumerate(row) if mask >> x & 1) for i, row in enumerate(reach)), reverse=True)
    return best, count, tuple(order[:r])


def assignment(g, r, target):
    # Ordinary independent BFS, followed by assignment via the subsets of columns.
    scores = {0: 0}
    for i in range(r):
        dist = {i: 0}
        q = [i]
        for u in q:
            x = g[u]
            while x:
                bit = x & -x
                v = bit.bit_length()-1
                if v not in dist:
                    dist[v] = 1+dist[u]
                    q.append(v)
                x ^= bit
        after = {}
        for used, d in scores.items():
            for j, t in enumerate(target):
                if not used >> j & 1:
                    m = used | (1 << j)
                    after[m] = min(after.get(m, len(g)*r), d+dist[t])
        scores = after
    return scores[(1 << r)-1]


def nearly_regular(ids, h):
    n = len(ids)
    assert h < n and h*n % 2
    pairs = {tuple(sorted((ids[i], ids[(i+k) % n]))) for i in range(n) for k in range(1, h//2+1)}
    pairs.update((ids[i], ids[i+n//2]) for i in range(n//2))
    return pairs


def exceptional(r, ell, short):
    j, h = ell-1, r-ell+1
    target = (r-1)*comb(r, j)-short
    assert r*h % 2 and j >= 2
    if short == 1:
        edges, reduced = nearly_regular(list(range(r)), h), [r-1]
    else:
        assert short == 3 and h == 3 and r >= 9
        edges = {(0, 1), (1, 2), (2, 3), (0, 3)} | nearly_regular(list(range(4, r)), h)
        reduced = list(range(4))

    def outside(i):
        return tuple(v for v in range(r) if i != v and tuple(sorted((i, v))) not in edges)

    thin = {outside(i) for i in reduced}
    dense = outside(r-1)
    cursor = r
    for mask in combinations(range(r), j):
        if mask == dense:
            y = cursor
        for _ in range(r-1-int(mask in thin)):
            edges.update((v, cursor) for v in mask)
            cursor += 1
    if short == 3:
        edges.update((v, cursor) for v in range(4, r))
        edges.add((y, cursor))
        cursor += 1
    assert cursor == target+r and len(edges) == lower(cursor, r, ell)
    return cursor, edges


def check(n, r, edges, expected):
    g = adjacency(n, edges)
    distance, count, target = farthest(g, r)
    assert distance == expected == assignment(g, r, target), (n, r, distance, expected)
    if comb(n, r) <= 60000:
        counts = depth_counts(g, r)
        assert sum(counts) == comb(n, r) and len(counts)-1 == distance
    print("n", n, "r", r, "edges", len(edges), "targets", comb(n, r),
          "potentials", count, "depth", distance, "witness", target)


def short_of_square(r, deficit):
    # Distinct noncentral leaves are all outer points.
    edges = set(combinations(range(r), 2))
    for i in range(deficit//2):
        edges.remove((2*i, 2*i+1))
    n = r
    for i in range(r):
        for _ in range(r-1-int(i < deficit)):
            edges.add((i, n))
            n += 1
    assert 2*len(edges) in (3*(n-r), 3*(n-r)+1)
    return n, edges


def crosscheck():
    # Exhaustive graph test including root distances greater than two.
    for n in range(4, 7):
        pairs = list(combinations(range(n), 2))
        checked = 0
        for size in range(n-1, len(pairs)+1):
            for edges in combinations(pairs, size):
                g = adjacency(n, edges)
                for r in range(2, n//2+1):
                    counts = depth_counts(g, r)
                    if sum(counts) == comb(n, r):
                        value, _, target = farthest(g, r)
                        assert len(counts)-1 == value == assignment(g, r, target)
                        checked += 1
        print("connected graph/seed sizes", n, checked)


if __name__ == "__main__":
    p = ArgumentParser(description=__doc__)
    p.add_argument("--exhaustive", action="store_true")
    args = p.parse_args()
    for n, r, ell in ((9, 3, 2), (22, 4, 3), (25, 5, 2)):
        check(n, r, design(n, r, ell), 2*r-ell)
    for r, ell, short in ((5, 3, 1), (7, 3, 1), (7, 5, 1), (9, 5, 1), (9, 7, 1), (9, 7, 3)):
        n, pairs = exceptional(r, ell, short)
        check(n, r, pairs, 2*r-ell)
    for r in range(3, 8):
        for delta in range(r-1):
            n, edges = short_of_square(r, delta)
            check(n, r, edges, 2*r-2)
    if args.exhaustive:
        crosscheck()
