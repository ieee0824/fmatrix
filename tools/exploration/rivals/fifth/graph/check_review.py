"""Check the arithmetic of DENSE_REVIEW.md without float rounding."""
from fractions import Fraction
from itertools import product
from math import ceil, comb


def review():
    endpoints = []
    for k, e, p, o in product((2, 3), range(87), range(4), (0, 1)):
        if p > k or e < 21*(k-1) or (o and e < 72+p):
            continue
        if k == 2 and p == 2 and e < 70:
            continue
        s = 25*e+49*(k-1)-148*(p+o)
        if s == 426:
            endpoints.append((k, e, p, o))
        else:
            assert s >= 451
    assert endpoints == [(2, 21, 1, 0)]
    # 21-point groups only. Excess over target at lambda < 3.
    for v, h, low in ((140, 4, 42), (144, 5, 42), (144, 6, 148)):
        for q in range(low, 173):
            gap = 44*(25*q+98-148*h-50*20-1812) + 98*20*max(0, v-q)
            assert gap >= 44*98
    gaps = []
    for j in range(14, 22):
        for u in range(j+1):
            for n1 in range(u+1):
                for n2 in range(u-n1+1):
                    copies = sum(comb(n, 2) for n in (n1, n2, u-n1-n2))
                    assert copies >= max(0, u-3)
                    assert 25*(j-1)*(j-u)+704*copies >= 25*(j-1)*(j-3)
        gaps.append(426*j*(21-j)-1812*comb(21-j, 2)+25*(j-1)*(j-3))
    assert min(gaps) == gaps[0] == 7271 and gaps[-1] == 9000
    result = 11976+Fraction(46, 74)+Fraction(4*min(gaps), 20*148)
    assert result == 11986+Fraction(331, 740)
    assert ceil(result) == 11987
    print("At least 14 points in K in every group", result, ceil(result))


if __name__ == "__main__":
    review()
