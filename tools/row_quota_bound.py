"""Check general pair-cover inequalities and an attaining nested bit layout."""
import argparse
from itertools import combinations
from math import comb

from armprobe.report import require
import row_order

ROOT = row_order.REPORT/"groups"/"quota"


def balanced(k, parts):
    small, large = divmod(k, parts)
    return parts*comb(small, 2)+small*large


def bounds(k, d, p):
    g = d-2*p+1
    # Average the number of edges induced by a random d-set. The
    # stronger term comes from g-1 consecutive closed neighborhoods.
    average = (p*comb(k, 2)+comb(d, 2)-1)//comb(d, 2)
    lower = max(average, balanced(k-p+1, g)-comb(p, 2))
    return lower, balanced(k, g)


def small():
    # Exact optima by iterating all labelled simple graphs. Subset
    # matching DP either omits the least vertex or matches it once.
    for k in range(2, 7):
        edges = list(combinations(range(k), 2))
        limit = 1 << len(edges)
        optimum = {(d, p): len(edges)+1 for d in range(2, k+1) for p in range(1, d//2+1)}
        for mask in range(limit):
            adj = [0]*k
            for j, (a, b) in enumerate(edges):
                if mask >> j & 1:
                    adj[a] |= 1 << b
                    adj[b] |= 1 << a
            nu, worst = [0]*(1 << k), [k]*(k+1)
            for s in range(1, 1 << k):
                first = s & -s
                rest = s ^ first
                best, choices = nu[rest], rest & adj[first.bit_length()-1]
                while choices:
                    bit = choices & -choices
                    choices ^= bit
                    best = max(best, 1+nu[rest ^ bit])
                nu[s] = best
                n = s.bit_count()
                worst[n] = min(worst[n], best)
            for key in optimum:
                d, p = key
                if worst[d] >= p:
                    optimum[key] = min(optimum[key], mask.bit_count())
        for (d, p), exact in optimum.items():
            lower, upper = bounds(k, d, p)
            require(lower <= exact <= upper, f"bound failed at {k},{d},{p}")
            yield dict(k=k, d=d, pairs=p, graphs=limit, lower=lower, exact=exact, upper=upper)


def prefix():
    # Nested partitions. New cross terms append to the one shared table.
    sizes = [(9, 9, 8)]*3+[(9, 8, 8)]*2
    one = sum(sizes, ())
    four = (9, 17)*3+(9, 16, 25)
    six = (26, 26, 26, 25, 25)
    seven = (51, 51, 26)
    # Reorder the last five parents before merging into 51+51+26.
    parent_groups = ((0, 3), (1, 4), (2,))
    sets = [frozenset((i,)) for i in range(128)]
    old, bits = set(), 0
    for p, widths in enumerate([one, four, four, four, six, six, seven, (128,)], 1):
        if p == 7:
            sets = [frozenset.union(*(sets[i] for i in group)) for group in parent_groups]
        else:
            new = []
            pos = 0
            for width in widths:
                part = frozenset()
                while len(part) < width:
                    part |= sets[pos]
                    pos += 1
                new.append(part)
            require(pos == len(sets), "lost columns")
            sets = new
        require(tuple(map(len, sets)) == widths and len(sets) <= 17-2*p, "prefix guarantee")
        edges = {edge for group in sets for edge in combinations(sorted(group), 2)}
        lower, upper = bounds(128, 16, p)
        width = (lower-1).bit_length()
        require(old <= edges and lower <= upper <= len(edges) <= 1 << width, "gap in bit certificate")
        bits += width
        old = edges
        yield dict(pairs=p, lower=lower, balanced=upper, nested=len(edges), groups=len(sets),
                   field_bits=width, pair_bits=bits, with_7bit_singles=bits+7*(16-2*p))


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true")
    args = parser.parse_args()
    row_order.output(ROOT/"small.csv", small(), args.check)
    row_order.output(ROOT/"bits.csv", prefix(), args.check)
