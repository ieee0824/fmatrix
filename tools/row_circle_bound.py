"""Check alternating matchings, distance caps, and the exact size of their final band."""
import argparse
from itertools import combinations
from math import comb

from armprobe.report import require
from row_order import output
from row_quota_bound import ROOT


def cap(n, p):
    return n//2-p+1


def keep(n, p, x):
    d = cap(n, p)
    if n % 2:
        return True
    if d % 2:
        return x % 2 == 0
    return x >= d


def table(n, p):
    d = cap(n, p)
    return {(x, step) for x in range(n) for step in range(1, d+1) if step < d or keep(n, p, x)}


def small():
    for n in range(4, 15):
        for p in range(2, n//2+1):
            d = cap(n, p)
            selected = table(n, p)
            forced, conflicts = set(), set()
            # Every row offers two matchings. Exclude every edge whose
            # undirected circular distance exceeds d. Large forward gaps
            # can instead use the reverse orientation of a short edge.
            for row in combinations(range(n), 2*p):
                options = []
                for parity in (0, 1):
                    edges = set()
                    for i in range(parity, 2*p, 2):
                        a, b = row[i], row[(i+1) % (2*p)]
                        g = (b-a) % n
                        if g > n-g:
                            a, g = b, n-g
                        edges.add((a, g))
                    if all(g <= d for _, g in edges):
                        options.append(edges)
                require(any(es <= selected for es in options), "uncovered row")
                if len(options) == 1:
                    forced.update(options[0])
                else:
                    for x, g in options[0]:
                        for y, h in options[1]:
                            if g == h == d:
                                conflicts.add((1 << x) | (1 << y))
            require(all((x, g) in forced for x in range(n) for g in range(1, d)), "missing forced edges")
            mask = sum(1 << x for x, g in forced if g == d)
            covers = [cand for cand in range(1 << n) if cand & mask == mask and
                      all(cand & edge for edge in conflicts)]
            cost = min(i.bit_count() for i in covers)
            count = sum(i.bit_count() == cost for i in covers)
            predicted = n if n % 2 else n//2 if d % 2 else n-d
            require(cost == predicted and len(selected) == n*(d-1)+cost, "final band minimum")
            if n % 2 == 0 and d % 2:
                require(count == 2, "nonunique parity")
            yield dict(n=n, p=p, radius=d, rows=comb(n, 2*p), final_band=cost,
                       optimum=len(selected), minimizers=count, unrestricted_floor=n*(n-2*p+1)//2)


def sums():
    # Start at the least selected column. For fixed first-phase sum s,
    # the ordered positive gaps have C(s-1,p-1) choices. For the other
    # phase the wrap gap is the number of allowed absolute origins.
    n, p = 128, 8
    total, ties = 0, 0
    rows = []
    for s in range(p, n-p+1):
        count = comb(s-1, p-1)*comb(n-s, p)
        total += count
        if s == n//2:
            ties = count
        chosen = min(s, n-s)
        limits = [(chosen-i)//(p-i) for i in range(p)]
        require(limits[0] <= 8 and limits[-2] <= 29 and limits[-1] <= 57, "field bounds")
        rows.append(dict(first=s, second=n-s, selected=chosen, cardinality=count,
                         smallest_max=limits[0], next_largest_max=limits[-2], largest_max=limits[-1]))
    require(total == comb(n, 2*p) and ties == 8*comb(63, 7)**2, "row count")
    return rows


def boundary():
    n, p = 128, 8
    selected = table(n, p)
    require(len(selected) == n*(n-2*p+1)//2 == 7232, "cardinality")
    require(len({tuple(sorted((x, (x+g) % n))) for x, g in selected}) == len(selected), "duplicates")
    # Any possible double-57 tie has every other gap 1. The starts
    # must differ by 57,59,...,71 modulo 128.
    distinct = set()
    constraints = set()
    for x in range(n):
        for j in range(p):
            y = (x+57+2*j) % n
            require(((x, 57) in selected) != ((y, 57) in selected), "bad tie")
            constraints.add(tuple(sorted((x, y))))
            row = tuple(sorted([(x+t) % n for t in range(57, 58+2*j)] +
                               [(y+t) % n for t in range(57, 72-2*j)]))
            require(len(set(row)) == len(row) == 16, "bad endpoints")
            distinct.add(row)
    require(len(constraints) == len(distinct) == 512, "double tie count")
    for x, y in sorted(constraints):
        yield dict(a=x, b=y, chosen=x if not x % 2 else y)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true")
    args = parser.parse_args()
    for name, rows in (("small", small()), ("sums", sums()), ("boundary", boundary())):
        output(ROOT/"circle"/(name+".csv"), rows, args.check)


if __name__ == "__main__":
    main()
