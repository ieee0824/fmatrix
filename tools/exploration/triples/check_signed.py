"""Finite checks of counting steps only. No performance measurements."""

from fractions import Fraction
from functools import lru_cache
from itertools import combinations, product
from math import comb


def verify_faces():
    cases = faces = 0
    for m in (12, 13):
        V = tuple(range(m))
        for t in range(m + 1):
            Z = set(V[:t])
            weights = {}
            for U in combinations(V, 4):
                possible = [tuple(i for i in U if i != z) for z in U if z in Z]
                for T in possible:
                    price = Fraction(1, 1 + len(Z.intersection(T)))
                    assert price == Fraction(1, len(possible))
                    if T in weights:
                        assert weights[T] == price
                    weights[T] = price
                faces += len(possible)
            saving = sum(1 - price for price in weights.values())
            exact = sum(Fraction(k, k + 1) * comb(t, k) * comb(m - t, 3 - k)
                        for k in range(1, min(4, t)))
            assert saving == exact and saving <= Fraction(353, 12) * t
            assert (t >= 2) == (saving > 0)
            cases += 1
    return cases, faces


def verify_patterns():
    sizes = (12, 13, 13, 13, 13) * 2
    internal = sum(comb(m, 2) for m in sizes)
    edges = internal + sum(m * sizes[i-1] for i, m in enumerate(sizes))
    triples = sum(comb(m, 3) for m in sizes)
    assert (edges, triples, edges + triples + sum(sizes)) == (2394, 2728, 5250)
    far = [{j for j in range(10) if (j-i)%10 not in (9, 0, 1)} for i in range(10)]
    low = 0
    for ns in product(range(6), repeat=7):
        if sum(ns) > 5:
            continue
        # Can every remote difference neighbor be included in the chosen row?
        cover = any(all(k <= 2 + int(a == i) for i,k in enumerate(ns)) for a in range(7))
        if not cover:
            assert max(ns) >= 4 and sum(k >= 2 for k in ns) == 1
        low += 1
    patterns = 0
    for j in range(1, 5):
        for J in combinations(range(10), j):
            for i in J:
                assert sum(sizes[u] for u in far[i]) >= 89
                assert sum(sizes[u] for u in far[i].difference(J)) >= 50
            patterns += 1
    c = Fraction(353, 12)
    assert 2*c/89 < Fraction(2, 3)
    assert Fraction(13, 100) + Fraction(1, 4) + c/50 == Fraction(581, 600) < 1
    return low, patterns


def verify_signed_obstructions():
    # Restrict the only two potentially interacting reads to T=(0,1,2),
    # y=3 and one possible extra z=4. If the y read is not a singleton,
    # it is a difference y-u, where u is one of T or z.
    cases = survivors = 0
    for a,b,extra,u in product((-1,1),(-1,1),(-1,0,1),(None,0,1,2,4)):
        possible = True
        for v in product((-1,0,1),repeat=5):
            if v[0]+a*v[1]+b*v[2]+extra*v[4] != 0:
                continue
            if v[3] != (v[u] if u is not None else 0):
                continue
            if sum(v[:4]):
                possible = False
                break
        assert possible == (a == b == 1 and (extra,u) in ((0,None),(1,4)))
        cases += 1
        survivors += int(possible)
    return cases, survivors


def verify_fourteen():
    sizes = (9,)*12 + (10,)*2
    assert sum(sizes) == 128
    triples = pairs = 0
    for i,m in enumerate(sizes):
        others = sizes[:i]+sizes[i+1:]
        # Full singleton targets are chosen freely. For every second double
        # group with no alternative, all its 2+2 completions are forced.
        minimum = 10**9
        for mask in range(1<<len(others)):
            half_units = 0
            for j,s in enumerate(others):
                if mask & (1<<j):
                    half_units += 2*s
                if (mask & ~(1<<j)) == 0:
                    half_units += comb(s,2)
            minimum = min(minimum, half_units)
        assert minimum == 36
        triples += min(others)*comb(m,3)
        pairs += minimum*comb(m,2)//2
    singles = 7 * min(sizes)**2
    assert (triples, pairs, singles, triples+pairs+singles) == (11232,9396,567,21195)
    return triples, pairs, singles, triples+pairs+singles


def verify_unequal():
    @lru_cache(None)
    def opt(width, groups, remaining):
        def price(m):
            return width * (comb(m, 3) + 2 * comb(m, 2))
        if groups == 1:
            return price(remaining)
        return min(price(m) + opt(width,groups-1,remaining-m)
                   for m in range(width,remaining-(groups-1)*width+1))
    scores = {}
    for b in range(5,10):
        scores[b] = b*(comb(b,3)+2*comb(b,2))+opt(b,13,128-b)+7*b*b
    assert scores[5] == 12085 and scores[9] == 21195
    assert min(scores[b] for b in range(6,10)) >= 14004
    return scores


def verify_radii():
    for m in range(4,33):
        c = Fraction(3*m*m-13*m+15,12)
        c4 = Fraction(3*m*m-15*m+21,12)
        for t in range(1,m+1):
            s = sum(Fraction(k, k+1) * comb(t,k)*comb(m-t,3-k)
                    for k in range(1,min(4,t)))
            assert s/t <= c
            if t >= 4:
                assert s/t <= c4
    out = []
    for r, sizes in ((1,(12,13,13,13,13)*2),(2,(10,11,11)*4)):
        m = max(sizes)
        g = len(sizes)
        c = Fraction(3*m*m-13*m+15,12)
        c4 = Fraction(3*m*m-15*m+21,12)
        N = min(sum(sizes[j] for j in range(g) if min((i-j)%g,(j-i)%g)>r)
                for i in range(g))
        L = N-(2*r+1)*m
        assert N>3*c and (3*L>4*c+2*m or N>4*c4)
        pairs = sum(comb(x,2) for x in sizes)+sum(
            sizes[i]*sizes[j] for i,j in combinations(range(g),2) if min(j-i,g+i-j)<=r)
        triples = sum(comb(x,3) for x in sizes)
        out.append((r,N,pairs,triples,pairs+triples+sum(sizes)))
    assert out == [(1,89,2394,2728,5250),(2,74,3348,1800,5276)]
    return out


if __name__ == '__main__':
    print('cardinality cases, charged faces', verify_faces())
    print('low-degree tuples, profitable block sets', verify_patterns())
    print('signed restricted configurations, survivors', verify_signed_obstructions())
    print('14-block lower bounds', verify_fourteen())
    print('14-block cost bound minimized at each smallest width', verify_unequal())
    print('radius, far vertices, pairs, triples, total', verify_radii())
