"""Bit lower bound and attaining prefix table for adjacent pairs of sorted rows."""
import argparse
from itertools import combinations
from math import comb

from armprobe.report import require
from row_order import output
from row_quota_bound import ROOT, balanced


def necessary(k, pairs, t):
    # A chain of b omitted intervals in the first n vertices extends
    # to a full bad row by appending the reserved suffix. Stab omitted
    # intervals with b-1 vertices. Every remaining gap is a clique.
    b = pairs-t+1
    n = k-2*(t-1)
    return balanced(n-b+1, b)


def worst(k, pairs, covered):
    """Minimum number of hits over all rows, with an attaining row."""
    # For the last available column hi, skip it or end the last pair
    # there. In the latter case, the previous row ends before lo.
    best = [[(0, ())] + [None]*pairs for _ in range(k+1)]
    for hi in range(k):
        for p in range(1, min((hi+1)//2, pairs)+1):
            value = best[hi][p]
            for lo in range(2*(p-1), hi):
                prev, path = best[lo][p-1]
                trial = prev+((lo, hi) in covered)
                if value is None or trial < value[0]:
                    value = trial, path+(lo, hi)
            best[hi+1][p] = value
    return best[k][pairs]


def small():
    # No matching choice here: the order of columns is significant.
    for k in range(2, 7):
        edges = {pair: 1 << i for i, pair in enumerate(combinations(range(k), 2))}
        for p in range(1, k//2+1):
            rows = [sum(edges[a, b] for a, b in zip(row[::2], row[1::2]))
                    for row in combinations(range(k), 2*p)]
            optimum = [len(edges)]*(p+1)
            for mask in range(1 << len(edges)):
                hits = min((mask & row).bit_count() for row in rows)
                optimum[hits] = min(optimum[hits], mask.bit_count())
            for t in range(1, p+1):
                value = min(optimum[t:])
                bound = necessary(k, p, t)
                require(0 < bound <= value, "small interval lower bound")
                yield dict(k=k, pairs=p, required=t, lower=bound, exact=value)


def layers(k):
    # Each pivot is a real column, excluded from both neighboring gaps.
    gaps = (18, 17, 18, 17, 18, 17, 17)
    cuts = tuple(sum(gaps[:i])+i-1 for i in range(1, len(gaps)))
    require(sum(gaps)+len(cuts) == k, "gap sizes")
    prev = set()
    order = []
    for pivots in (cuts, cuts[1::2], cuts[3:4], ()):
        sizes = []
        clique = set()
        start = 0
        for end in (*pivots, k):
            sizes.append(end-start)
            clique.update(combinations(range(start, end), 2))
            start = end+1
        require(prev < clique, "non-nested cliques")
        order.extend(sorted(clique-prev))
        require(len(order) == sum(comb(size, 2) for size in sizes), "bad prefix")
        yield tuple(sizes), tuple(order)
        prev = clique


def certificate():
    k, pairs = 128, 8
    widths = [(necessary(k, pairs, t)-1).bit_length() for t in range(1, pairs+1)]
    tables = list(layers(k))
    complete = tables[-1][1]
    require(len(complete) == len(set(complete)) == comb(k, 2), "pair inventory")
    require(sum(widths) == 90 and len(set(widths)) == len(tables), "unexpected bit floor")
    for w, (sizes, prefix) in zip(sorted(set(widths)), tables, strict=True):
        required = sum(b <= w for b in widths)
        require(len(prefix) <= 1 << w and complete[:len(prefix)] == prefix, "capacity")
        set_prefix = set(prefix)
        count, path = worst(k, pairs, set_prefix)
        require(count == pairs-len(sizes)+1 and count >= required, "coverage")
        require(len(path) == len(set(path)) == 2*pairs and path == tuple(sorted(path)), "witness")
        require(sum(pair in set_prefix for pair in zip(path[::2], path[1::2])) == count, "witness count")
        actual, _ = worst(k, pairs, set(complete[:1 << w]))
        require(actual >= count, "padded prefix coverage")
        for t in range(required-widths.count(w)+1, required+1):
            yield dict(field=t, lower_entries=necessary(k, pairs, t), bits=w, gaps=" ".join(map(str, sizes)),
                       entries=len(prefix), guaranteed=count, full_prefix_min=actual,
                       witness=" ".join(map(str, path)))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true")
    args = parser.parse_args()
    for name, rows in (("fields", certificate()), ("small", small())):
        output(ROOT/"adjacent"/(name+".csv"), rows, args.check)


if __name__ == "__main__":
    main()
