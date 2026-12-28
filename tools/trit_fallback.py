"""Exact tests for injective fallbacks of a shifted Arm table lookup."""
from collections import Counter
from itertools import combinations, product

from trit_bitplane import magnitudes, require
from trit_lookup_rank import POINTS, basis, index
from trit_review_28 import CUBE, dot, weights


def inner_equalities(ids, slots):
    first = {}
    for p,i in zip(POINTS,ids,strict=True):
        if i >= slots:
            continue
        if i in first:
            yield tuple(a-b for a,b in zip(p,first[i]))
        else:
            first[i] = p


def classify(ids, slots):
    # T is affine. The fallback G is another injective affine map.
    out = [p for p,i in zip(POINTS,ids,strict=True) if i >= slots]
    if len(out) <= 1:
        # Equal to a constant fallback on the actually used inputs.
        return "fixed"
    if len(out) > 81:
        return "size"
    inside = basis(inner_equalities(ids,slots))
    if len(inside) >= 5:
        return "constant"
    if len(basis(out)) == 6:
        return "span"
    for a,b in combinations(out, 2):
        d = tuple(x-y for x,y in zip(a,b))
        if len(basis((*inside,d))) == len(inside):
            return "tied"
    raise ValueError(("unresolved fallback",slots,ids))


def check():
    result = {n: Counter() for n in (16,32,48,64)}
    for p in weights():
        for bias in range(magnitudes(p)-128,128-magnitudes(p)):
            codes = [dot(p,x)+bias for x in CUBE]
            for args in product(range(1,9),range(2),range(2)):
                ids = [index(a,*args) for a in codes]
                for n,c in result.items():
                    c[classify(ids,n)] += 1
    return result


def main():
    for slots,c in check().items():
        require(sum(c.values()) == 4672, c)
        print(slots,dict(c))


if __name__ == "__main__":
    main()
