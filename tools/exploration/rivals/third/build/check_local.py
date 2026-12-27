"""Certify local rigidity after changing pairs and singletons at <=3 vertices."""
from collections import Counter
from functools import lru_cache
from itertools import combinations, combinations_with_replacement, permutations, product
from check_star import W, BLOCK, ALL, NEIGH, drop, cover, PEERS, TRIP

ONE = ((1,2,2,2,8),(1,2,2,5,5),(1,2,2,10),(1,4,5,5),(1,1,2,11),
       (1,1,1,2,2,8),(1,1,1,2,5,5),(1,1,13),(1,14),(1,1,1,4,4,4))
TWO = ((2,2,5,5),(4,5,5),(2,2,2,8),(1,1,2,5,5),(1,1,2,2,8),
       (1,2,2,2,7),(1,2,2,4,5))
CANON = tuple(tuple(sorted((*NEIGH[i], 7))) for i in ALL)


def patterns(shapes, total):
    assert all(sum(s) == total for s in shapes)
    return sorted({r for s in shapes for r in permutations(s + (0,)*(7-len(s)))})


def build_pool():
    store = [dict() for _ in ALL]
    for r in patterns(ONE, 15):
        if any(r[j] > W[j] for j in ALL):
            continue
        support = tuple(j for j in ALL if r[j] and cover(drop(r,j)) <= 6)
        if cover(r) <= 6:
            support += (7,)
        for i in ALL:
            if sum(r[j] for j in PEERS[i]) <= 1:
                assert support
                # The singleton x cannot belong to a triple here.
                store[i][r] = support
    return store


def frontier(store, i, n, margin):
    # Counts in the seven core types and the option of storing the singleton.
    base = tuple(n[j] if j in NEIGH[i] else 0 for j in ALL)+(1,)
    budget = sum(base) + margin
    table = set()
    for r, tags in store[i].items():
        if any(r[j] > n[j] for j in ALL):
            continue
        clause = tuple((j,n[j]-r[j]+1 if j != 7 else 1) for j in tags)
        table.add(clause)
    table = sorted(table, key=lambda c:(len(c),-min(k for _,k in c),c))
    visited, leaves = set(), {base}

    def search(v):
        if v in visited:
            return
        visited.add(v)
        if all(p >= q for p,q in zip(v,base)):
            return
        left = budget - sum(v)
        branch = None
        for c in table:
            if any(v[j] >= t for j,t in c):
                continue
            options = [(j,t) for j,t in c if t-v[j] <= left]
            if not options:
                return
            if branch is None or len(options) < len(branch):
                branch = options
                if len(branch) == 1:
                    break
        if branch is None:
            leaves.add(v)
            return
        for j,t in branch:
            search(v[:j] + (t,) + v[j+1:])

    search((0,)*8)
    assert all(any(base[j] >= t for j,t in c) for c in table)
    # The search includes every value <= the canonical cost. This lower bound
    # makes the per-vertex budget below safe when other defects save one each.
    assert min(map(sum, leaves)) >= sum(base)-1
    choices = [v for v in leaves
               if not any(u!=v and all(p>=q for p,q in zip(v,u)) for u in leaves)]
    return base, choices


@lru_cache(None)
def reductions(i, mask, r):
    out = []
    if 7 in mask:
        out.append(r)
    for j in mask:
        if j != 7 and r[j]:
            out.append(drop(r,j))
    for j,k in TRIP[i]:
        if r[j] and r[k] > int(j==k):
            out.append(drop(drop(r,j),k))
    return tuple(out)


PAIR_ROWS = [r for r in patterns(TWO,14) if all(r[t] <= W[t]-6 for t in ALL)]


@lru_cache(None)
def required(i,u,j,v):
    # No direct pair xy. A joint triple is possible only within one block.
    for r in PAIR_ROWS:
        if BLOCK[i] == BLOCK[j] and any(r[k] and cover(drop(r,k))<=6 for k in PEERS[i]):
            continue
        if not any(cover(z)<=5 for y in reductions(i,u,r) for z in reductions(j,v,y)):
            return r
    return None


def solve(k, store):
    bins = Counter()
    for D in combinations_with_replacement(ALL, k):
        bins["defect multisets"] += 1
        e = sum(j in NEIGH[i] for i,j in combinations(D,2))
        n = tuple(W[j]-D.count(j) for j in ALL)+(1,)
        stars = {i:frontier(store,i,n,e+k-1) for i in set(D)}
        base = sum(sum(stars[i][0]) for i in D)
        # Relabelling only within a triple block leaves the original problem unchanged.
        labels = {p for p in permutations(D)
                  if all(BLOCK[i]==BLOCK[j] for i,j in zip(D,p))}
        for combo in product(*(stars[i][1] for i in D)):
            h = base + e - sum(map(sum,combo))
            if h < 0:
                continue
            bins["candidates"] += 1
            assert h <= 3
            assert all(all(v[j] in (0,n[j]) for j in range(8)) for v in combo)
            assert all(v[7] == 1 for v in combo)
            masks = tuple(tuple(j for j,x in enumerate(v) if x) for v in combo)
            req = sum(required(D[i],masks[i],D[j],masks[j]) is not None
                      for i,j in combinations(range(k),2))
            if req > h:
                bins["too many required pairs"] += 1
                continue
            restored = max(sum(m == CANON[i] for m,i in zip(masks,p)) for p in labels)
            assert restored > h-req, (D,masks,h,req,restored)
            bins["inductive reductions"] += 1
    print(k, "free points", dict(bins))


def main():
    store = build_pool()
    print("one-point witnesses by type", list(map(len,store)))
    print("two-point candidate rows", len(PAIR_ROWS))
    for k in (1,2,3):
        solve(k,store)
    print("all checks passed")


if __name__ == "__main__":
    main()
