"""Exact star optimisation in the canonical C7 covering. Python standard library.
All seven right-hand pair incidences and the singleton of x are free.
All triples and all entries away from x remain unchanged.
"""
from functools import lru_cache
from itertools import combinations_with_replacement
from math import comb

W = (10, 22, 11, 21, 21, 21, 22)
BLOCK = (0, 1, 0, 2, 3, 4, 5)
ALL = tuple(range(7))
NEIGH = tuple(((i-1) % 7, i, (i+1) % 7) for i in ALL)
PEERS = tuple(tuple(j for j in ALL if BLOCK[j] == BLOCK[i]) for i in ALL)
TRIP = tuple(tuple(combinations_with_replacement(row, 2)) for row in PEERS)


def drop(r, i):
    return r[:i] + (r[i]-1,) + r[i+1:]


@lru_cache(None)
def cover(r):
    """Minimum exact number of entries to cover r vertices not including x."""
    if not any(r):
        return 0
    i = next(i for i in ALL if r[i])
    q = drop(r, i)
    lower = (sum(r)+2)//3
    best = sum(r)
    for j, k in TRIP[i]:
        if not q[j] or q[k] <= int(j == k):
            continue
        best = min(best, 1 + cover(drop(drop(q, j), k)))
        if best == lower:
            return best
    for j in NEIGH[i]:
        if q[j]:
            best = min(best, 1 + cover(drop(q, j)))
            if best == lower:
                return best
    return min(best, 1 + cover(q))


def rows(total=15, dim=7):
    if dim == 1:
        yield (total,)
    else:
        for a in range(total+1):
            for rem in rows(total-a, dim-1):
                yield (a,) + rem


def clauses():
    """A clause lists (variable, minimum value) alternatives. Variables 0..6
    count incident pairs and 7 is the singleton. Uncovered rows must be hit.
    For each row, any usable triple containing x removes the entire constraint.
    """
    tables = [set() for _ in ALL]
    row_count = [0] * 7
    for r in rows():
        if any(r[i] > W[i] for i in ALL):
            continue
        sing = ((7, 1),) if cover(r) <= 6 else ()
        good = [j for j in ALL if r[j] and cover(drop(r, j)) <= 6]
        tri = set()
        for j, k in combinations_with_replacement(ALL, 2):
            if BLOCK[j] != BLOCK[k] or not r[j] or r[k] <= int(j == k):
                continue
            if cover(drop(drop(r, j), k)) <= 6:
                tri.add(BLOCK[j])
        for i in ALL:
            if r[i] >= W[i]:
                continue
            row_count[i] += 1
            if BLOCK[i] in tri:
                continue
            opts = tuple((j, W[j]-int(i == j)-r[j]+1) for j in good) + sing
            assert opts
            tables[i].add(opts)
    return tables, row_count


def dominates(strong, weak):
    # Meeting strong suffices to meet weak.
    w = dict(weak)
    return all(j in w and w[j] <= limit for j, limit in strong)


def minimal_clauses(table):
    ordered = sorted(table, key=lambda c: (len(c), -sum(v for _, v in c), c))
    kept = []
    for c in ordered:
        if not any(dominates(q, c) for q in kept):
            kept.append(c)
    return kept


def star_minimum(i, table):
    base = tuple(W[j]-int(i == j) if j in NEIGH[i] else 0 for j in ALL)+(1,)
    assert all(any(base[j] >= v for j, v in c) for c in table)
    clauses = minimal_clauses(table)
    best = sum(base)
    winners = {base}
    visited = set()

    def dfs(r):
        nonlocal best, winners
        cost = sum(r)
        if cost > best or r in visited:
            return
        visited.add(r)
        branch = None
        priority = None
        for c in clauses:
            if any(r[j] >= t for j, t in c):
                continue
            alternatives = [(j, t) for j, t in c if cost+t-r[j] <= best]
            if not alternatives:
                return
            rank = (len(alternatives), -min(t-r[j] for j, t in alternatives))
            if priority is None or rank < priority:
                branch, priority = alternatives, rank
                if len(alternatives) == 1:
                    break
        if branch is None:
            if cost < best:
                winners.clear()
                best = cost
            winners.add(r)
            return
        for j, t in branch:
            dfs(r[:j]+(t,)+r[j+1:])

    dfs((0,)*8)
    assert all(sum(q) == best for q in winners)
    assert all(all(any(q[j] >= t for j, t in c) for c in table) for q in winners)
    return base, best, sorted(winners), len(clauses), len(visited)


def main():
    assert sum(W) == 128
    assert sum(comb(n,2)+n*W[(i+1)%7] for i,n in enumerate(W)) == 3449
    assert sum(comb(sum(W[i] for i in ALL if BLOCK[i] == b), 3) for b in set(BLOCK)) == 8400
    tables, counts = clauses()
    for i, table in enumerate(tables):
        base, best, winners, remaining, nodes = star_minimum(i, table)
        print("type", i, "rows", counts[i], "clauses", len(table), "kept", remaining,
              "search nodes", nodes, "canonical cost", sum(base), "best", best,
              "table", 11977-sum(base)+best, "optima", len(winners))
        for winner in winners[:6]:
            print("   degrees+singleton", winner, "canonical" if winner == base else "alternative")
    print("cover DP", cover.cache_info())


if __name__ == "__main__":
    main()
