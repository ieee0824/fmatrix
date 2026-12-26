"""Exact capacity of a shared partial-sum dictionary read twice.

Requires the empty mask and all n singletons. The h additional entries
can be arbitrary distinct binary masks. An output is an ordinary sum of
two entries. Excess overlap is illegal, even if it happens to cancel on
a particular right operand.
"""
from argparse import ArgumentParser
from collections import Counter
from itertools import combinations, product
from math import comb
from random import Random

from armprobe.report import require
from row_order import output
import row_public

ROOT = row_public.ROOT/"joint"


def bound(n, h):
    ceiling = 1+comb(1+n+h, 2)
    slack = max(0, 18*h-9*n, 24*h-14*n)
    return ceiling-3*h-(slack+5)//6


def make(n, h):
    require(n >= 5 and 0 <= h < n, "joint parameter range")
    family = [0]+[1 << i for i in range(n)]

    def add(*vertices):
        require(len(set(vertices)) == len(vertices) and min(vertices) >= 0 and max(vertices) < n,
                "bad block")
        family.append(sum(1 << j for j in vertices))

    if 2*h <= n:
        for i in range(h):
            add(2*i, 2*i+1)
    elif 6*h <= 5*n:
        # The first and second copy of the same position are the two
        # ends of a matching edge, except for the optional P3 endpoints.
        d = n//2
        for i in range(d):
            if n % 2 and i == d-1:
                add(i, 2*d)
                add(2*d, i+d)
            else:
                add(i, i+d)
        for i in range(h-(n+1)//2):
            if n == 5:
                add(0, 1, 3)
            else:
                add(3*i, 3*i+1, 3*i+2)
    else:
        def six(start):
            for i in range(3):
                add(start+i, start+i+3)
            add(start, start+1, start+2)
            add(start+3, start+4, start+5)

        if n % 3 == 0:
            six(0)
            p = 6
        elif n % 3 == 1:
            add(0, 3)
            add(1, 4)
            add(2, 6)
            add(6, 5)
            add(0, 1, 2)
            add(3, 4, 5)
            p = 7
        else:
            add(0, 1)
            p = 2
        for _ in range(n-h-1):
            six(p)
            p += 6
        require(p <= n and (n-p) % 3 == 0, "terminal block")
        for j in range(p, n, 3):
            add(j, j+1)
            add(j+1, j+2)
            add(j, j+2)
    require(len(family) == len(set(family)) == n+h+1, "duplicate or missing mask")
    return family


def pairs(family):
    return {0} | {x | y for x, y in combinations(family, 2) if not x & y}


def local(p, t, r):
    # Units of 1/60 of a lost pair. p,t,r = counts incident to one
    # point of size 2, 3, and 4..6 respectively. Sets >=7 pay directly.
    loss = (100*comb(p, 2)+(60 if p == 1 else 40)*p*t+45*comb(t, 2)
            +30*p*r+20*t*r+12*comb(r, 2))
    return (loss-90*p-60*t-30*r+90, loss-120*p-80*t-45*r+140)


def verify_local():
    # Beyond p=2,t=2,r=4 the corresponding forward differences are
    # at least 200,90,48 minus at most 120,80,45.
    for v in product(range(3), range(3), range(5)):
        require(min(local(*v)) >= 0, "vertex charge "+str(v))


def charges(n, extra):
    # Independent audit on a concrete family. First account for all
    # collisions as explicit unordered pairs, then check each inequality.
    base = [0]+[1 << i for i in range(n)]
    f = base+list(extra)
    require(len(f) == len(set(f)), "repeated input")
    h = len(extra)
    edges, triples, rest = [[a for a in extra if lo <= a.bit_count() <= hi]
                             for lo, hi in ((2, 2), (3, 3), (4, 6))]
    isolated = [a for a in extra if a.bit_count() >= 7]
    actual = 1+comb(len(f), 2)-len(pairs(f))
    direct = 3*h+sum(a.bit_count()-3 for a in rest+isolated)
    # Count losses from edge-edge collisions, edge + singleton
    # redundancies and edge-triple contacts independently.
    e2 = sum(bool(a & b) for a, b in combinations(edges, 2))
    counts = Counter(a | (1 << v) for a in edges for v in range(n) if not a >> v & 1)
    counts.update(triples)
    e3 = sum(x-1 for x in counts.values())
    e3 += sum(bool(a & b) for a in edges for b in triples)
    x3 = sum(bool(a & b) for a, b in combinations(triples, 2))
    counts = Counter(a | (1 << v) for a in triples for v in range(n) if not a >> v & 1)
    x3 += sum(x-1 for x in counts.values())
    x4 = sum(bool(a & b) for a in edges+triples for b in rest)
    x4 += sum(bool(a & b) for a, b in combinations(rest, 2))
    exact = direct+e2+e3+x3+x4
    low = mid = high = 0
    for i in range(n):
        p, t, r = (sum(a >> i & 1 for a in group) for group in (edges, triples, rest))
        low += 100*comb(p, 2)+(60 if p == 1 else 40)*p*t
        mid += 45*comb(t, 2)
        high += 30*p*r+20*t*r+12*comb(r, 2)
        require(min(local(p, t, r)) >= 0, "negative local charge")
    require(60*(e2+e3) >= low and 60*x3 >= mid and 60*x4 >= high, "double-counted charge")
    require(actual >= exact and 60*exact >= 60*direct+low+mid+high, "explicit collisions")
    floor = 180*h+max(0, 180*h-90*n, 240*h-140*n)
    require(60*direct+low+mid+high >= floor, "weak certificate")
    require(actual >= 1+comb(len(f), 2)-bound(n, h), "upper bound")
    return actual


def thresholds():
    for n in range(5, 129):
        for h in range(n):
            units = make(n, h)
            result = pairs(units)
            require(len(result) == bound(n, h), f"unattained {n} {h}")
            if n == 128 or n <= 10 or h in {0, n//2, 5*n//6, n-1}:
                charges(n, units[n+1:])
            if n == 128:
                counts = Counter(x.bit_count() for x in result)
                yield dict(n=n, extra=h, entries=len(units), table_B=8*len(units),
                           rows=len(result), bits=(len(result)-1).bit_length(),
                           loss=1+comb(len(units), 2)-len(result),
                           **{f"weight{i}": counts[i] for i in range(7)})


def all_small():
    # A bit set of attainable OR masks lets the n=6 case examine every
    # family, not just those whose entries are pairs and triples.
    for n in (5, 6):
        base = [0]+[1 << i for i in range(n)]
        extra = [v for v in range(1 << n) if v.bit_count() >= 2]
        pair = [[(1 << (a+b)) if not a & b else 0 for b in range(1 << n)] for a in range(1 << n)]
        init = sum(1 << v for v in range(1 << n) if v.bit_count() <= 2)
        single = {x: sum(pair[x][y] for y in base) for x in extra}
        tried = [0]*n
        counts = [0]*n
        best = [0]*n

        def extend(selected, start, reached):
            h = len(selected)
            tried[h] += 1
            size = reached.bit_count()
            if size > best[h]:
                best[h], counts[h] = size, 0
            counts[h] += int(size == best[h])
            if h+1 == n:
                return
            for i in range(start, len(extra)):
                x = extra[i]
                row = reached | single[x]
                for y in selected:
                    row |= pair[x][y]
                extend(selected+(x,), i+1, row)
        extend((), 0, init)
        for h in range(n):
            require(tried[h] == comb(len(extra), h) and best[h] == bound(n, h), "brute force")
            yield dict(n=n, extra=h, tried=tried[h], best=best[h], matching=counts[h])


def stress():
    r = Random(73871)
    for n in range(5, 33):
        for _ in range(64):
            size = r.randrange(1, min((1 << n)-n-1, 4*n)+1)
            chosen = set()
            while len(chosen) < size:
                k = r.randint(2, min(10, n))
                chosen.add(sum(1 << i for i in r.sample(range(n), k)))
            charges(n, list(chosen))


if __name__ == "__main__":
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true")
    args = parser.parse_args()
    verify_local()
    stress()
    output(ROOT/"capacity.csv", thresholds(), args.check)
    output(ROOT/"small.csv", all_small(), args.check)
    print("checked 45 charges, 1792 families, all n=5..128 constructions and n=5,6 optima")
