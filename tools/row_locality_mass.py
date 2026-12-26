"""Exact joint counts of short pair hits under uniform 16-of-128 selection."""
import argparse
from collections import Counter, defaultdict
from itertools import product
from math import comb

from armprobe.report import require
import row_order
from row_locality_arm import FOLDER

SPLITS = ((13, 13),)*3+((13, 12),)*2


def prefix_counts():
    # Independent coefficient extraction counting just the odd half groups.
    states = {(0, 0): 1}
    for w in sum(SPLITS, ()):
        new = defaultdict(int)
        for (d, odd), count in states.items():
            for i in range(min(w, 16-d)+1):
                new[d+i, odd+i%2] += count*comb(w, i)
        states = new
    hits = Counter()
    for (d, odd), count in states.items():
        if d == 16:
            hits[min(6, (16-odd)//2)] += count
    return hits


def joint():
    # The second scan proceeds in the same parent order as the first.
    # Process both quotas for the current parent before advancing.
    states = {(0, 0, 0, 0, 0): 1}
    for left, right in SPLITS:
        new = defaultdict(int)
        for (d, a, b, short, odd), count in states.items():
            for x in range(min(left, 16-d)+1):
                for y in range(min(right, 16-d-x)+1):
                    l = min(x//2, 2-a)
                    r = min(y//2, 2-a-l)
                    rest_x, rest_y = x-2*l, y-2*r
                    take = min((rest_x+rest_y)//2, 4-b)
                    cross = int(rest_x % 2 == 1 and take > rest_x//2)
                    key = (d+x+y, a+l+r, b+take, short+take-cross, odd+x%2+y%2)
                    new[key] += count*comb(left, x)*comb(right, y)
        states = new
    counts, marginal = Counter(), Counter()
    for (d, a, b, short, odd), count in states.items():
        if d != 16:
            continue
        base, local = a+short, min(6, (16-odd)//2)
        require(a == 2 and b == 4 and 2 <= base <= local <= 6 and local >= 3, "pair counts")
        counts[base, local] += count
        marginal[local] += count
    require(counts.total() == comb(128, 16) and marginal == prefix_counts(), "coefficient mismatch")
    return counts


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--check", action="store_true")
    args = ap.parse_args()
    hist = joint()
    rows = [dict(base=i, local=j, subsets=hist[i, j]) for i, j in product(range(2, 7), range(3, 7))]
    row_order.output(FOLDER/"mass.csv", rows, args.check)
    print("uniform rows", hist.total(), "improved", sum(c for (a, b), c in hist.items() if b > a))
    for j in range(2):
        print("expected hits", sum(k[j]*c for k, c in hist.items())/hist.total())


if __name__ == "__main__":
    main()
