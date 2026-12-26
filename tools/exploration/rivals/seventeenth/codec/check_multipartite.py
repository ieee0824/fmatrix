"""Cross-check the rooted complete multipartite constructions without timing them."""
from collections import Counter
from itertools import accumulate, chain, combinations, combinations_with_replacement
from math import comb
from pathlib import Path
from random import Random
import sys

sys.path.insert(0, str(Path(__file__).resolve().parents[4]))
from row_token_bounds import adjacency
from row_token_dual import assignment, farthest


def partitions(n, cap):
    if n == 0:
        yield ()
    for g in range(min(cap, n), 0, -1):
        for rest in partitions(n-g, g):
            yield (g,)+rest


def profile(r, sizes):
    if sizes == (r-1, 1):
        return ((1,)*(r-1), (r-1,))
    parts = []
    for g in sizes:
        q, d = divmod(r-2+g%2, (g+1)//2)
        parts.append((q+1,)*d + (q,)*(g-d))
    return tuple(parts)


def totals(parts):
    leaves = tuple(chain.from_iterable(parts))
    return len(leaves), sum(leaves), leaves


def graph(parts):
    r, m, leaves = totals(parts)
    ids = list(chain.from_iterable([i]*len(group) for i, group in enumerate(parts)))
    edges = {(i, j) for i, j in combinations(range(r), 2) if ids[i] != ids[j]}
    n = r
    for i, count in enumerate(leaves):
        for _ in range(count):
            edges.add((i, n))
            n += 1
    assert n == r+m
    assert len(edges) == m + comb(r, 2)-sum(comb(len(a), 2) for a in parts)
    return adjacency(n, edges), len(edges)


def local(r, m, group):
    outside, g = m-sum(group), len(group)
    values = accumulate(sorted(group, reverse=True), initial=0)
    return max(g-2*v+min(r, a)-max(0, r-a-v-outside) for v, a in enumerate(values))


def formula(parts):
    r, m, a = totals(parts)
    assert m >= r
    b = next(i for i, s in enumerate(accumulate(sorted(a, reverse=True)), 1) if s >= r)
    return r+max(r-b, max(local(r, m, g) for g in parts))


def verify_state(parts):
    r, m, _ = totals(parts)
    matrix, edges = graph(parts)
    d, count, target = farthest(matrix, r)
    assert 0 < count <= 3**r
    assert d == formula(parts) == assignment(matrix, r, target), (parts, d)
    return d, edges


def dense(r):
    """One concrete construction per m. The lower bound for general
    graphs is a separate proof, not an outcome of this program.
    """
    n = 0
    for m in range(r*r-3*r+3, r*(r-1)+1):
        q = max((r*(r-2)+1)//2, (m+1)//2)
        if r == 7 and m == 31:
            parts = ((3, 3, 3), (5, 5), (6,), (6,))
            q -= 1
        else:
            missing = comb(r, 2)-q
            sizes = (2,)*missing + (1,)*(r-2*missing)
            extra = 2*q-m
            parts = []
            for g in sizes:
                group = []
                for _ in range(g):
                    take = min(extra, r-g)
                    group.append(r-g-take)
                    extra -= take
                parts.append(tuple(group))
            assert not extra
        d, edges = verify_state(parts)
        assert d == 2*r-2 and edges == m+q, (r, m, d, edges)
        n += 1
    return n


def local_boundary(r):
    """Exhaustive up to r leaves per root, enough to violate even
    the global cap. At M >= r the shortfall in (2) vanishes.
    """
    seen = 0
    for g in range(1, r):
        cap = sum(profile(r, (g,))[0]) if g != r-1 else None
        t = (g+1)//2
        for seq in combinations_with_replacement(range(r+1), g):
            a = tuple(reversed(seq))
            total = sum(a)
            top = tuple(accumulate(a))
            for outside in range(max(0, r-total), r+1):
                seen += 1
                m = total+outside
                legal = a[0] < r and local(r, m, a) <= r-2
                bounds = tuple(r-g+2*v-2 for v in range(1, t+1))
                by_floor = (g-max(0, r-outside) <= r-2 and a[0] < r and all(
                    top[v-1] <= max(k, (r-v-outside+k)//2) for v, k in enumerate(bounds, 1)))
                assert legal == by_floor, (r, a, outside)
                if m >= 2*r-3 or g <= r-2 and m >= 2*r-4:
                    # For g=r-1 the lone outside root must also pass
                    # the global cap. Include it on both sides.
                    short = all(top[v] <= k for v, k in enumerate(bounds))
                    if g < r-1 or outside < r:
                        assert legal == short, (r, a, outside)
                if g == r-1:
                    excess = sum(max(0, x-1) for x in a)
                    assert legal == (3*excess+outside <= g), (r, a, outside)
                else:
                    q, d = divmod(r-2+g%2, t)
                    tight = (min(a) >= q and sum(a[:t]) == t*q+d and all(x == q for x in a[t:]))
                    assert (not legal or total <= cap) and (legal and total == cap) == tight
    return seen


def dynamic(r):
    """Exact capacity, no truncation at m. Preserve the best saving at
    every leaf count, including counts beyond one requested threshold.
    """
    dp = [dict() for _ in range(r+1)]
    dp[0][0] = 0
    for i in range(r):
        for g in range(1, min(r-2, r-i)+1):
            t = (g+1)//2
            s = r-2+g%2
            cap = s+(g-t)*(s//t)
            for m, old in dp[i].items():
                dp[i+g][m+cap] = max(old+comb(g, 2), dp[i+g].get(m+cap, -1))
    dp[r][2*r-2] = max(comb(r-1, 2), dp[r].get(2*r-2, -1))
    return dp[r]


def frontier(r):
    by_cap, rivals = {}, []
    for sizes in partitions(r, r-1):
        parts = profile(r, sizes)
        assert formula(parts) <= 2*r-2
        _, m, _ = totals(parts)
        saved = sum(comb(g, 2) for g in sizes)
        by_cap[m] = max(by_cap.get(m, -1), saved)
        if saved > r//2:
            rivals.append((m, saved, sizes))
    assert by_cap == dynamic(r)
    best = max(m for m, _, _ in rivals)
    assert best == (2*r*r-7*r+10+3*(r%2))//2
    regular = (3,) + (2,)*(r//2-2)+(1,)*(r%2+1)
    winners = {regular}
    if r == 10:
        winners.add((4,)+(1,)*6)
    assert {(s, p) for m, s, p in rivals if m == best} == {(r//2+1, p) for p in winners}
    return len(rivals), winners


def main():
    rng = Random(700003)
    counts = Counter()
    for r in range(6, 31):
        n, winners = frontier(r)
        counts["partitions beating matching in saved edges"] += n
        if r <= 9:
            counts["local profiles"] += local_boundary(r)
        if r <= 10:
            counts["dense"] += dense(r)
            for sizes in sorted(winners):
                d, _ = verify_state(profile(r, sizes))
                assert d == 2*r-2
                counts["winners"] += 1
        if r <= 8:
            for sizes in partitions(r, r-1):
                for _ in range(2):
                    parts = tuple(tuple(rng.randrange(r+1) for _ in range(g)) for g in sizes)
                    if totals(parts)[1] >= r:
                        verify_state(parts)
                        counts["random"] += 1
            for parts in (((2,)+(1,)*(r-2), (r-4,)),
                          ((3,)+(1,)*(r-3), (r-5,), (0,))):
                d, _ = verify_state(parts)
                assert d == 2*r-2 and parts[0][0] > r-len(parts[0])
                counts["sharp boundary"] += 1
    print("multipartite checks", dict(counts))


if __name__ == "__main__":
    main()
