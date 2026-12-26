"""Rational union bounds for identifying equal-count column groups."""
from fractions import Fraction as F
from itertools import combinations
from math import comb


def bias(n, d, h):
    # Difference of the probabilities of even and odd intersection sizes.
    num = sum((-1)**j * comb(h, j)*comb(n-h, d-j) for j in range(d+1))
    return F(num, comb(n, d))


def constant(m, t):
    return ((1+t)/2)**m + ((1-t)/2)**m


def regular(n, d, m):
    # Complementing all coordinates exchanges indicators in the same
    # coset, so each size-h term uses only half the labelled subsets.
    return sum(F(comb(n, h), 2)*constant(m, bias(n, d, h)) for h in range(1, n))


def planted(n, d, g, m):
    t = max(abs(bias(n, d, h)) for h in range(1, n))
    choices = (1 << (n-1))-1
    return sum(comb(g, b)*choices**b*constant(m, t**b) for b in range(1, g+1))


def small():
    for n in range(2, 10):
        for d in range(1, n):
            draws = [sum(1 << i for i in v) for v in combinations(range(n), d)]
            for h in range(n+1):
                opposite = [(-1)**((v & ((1 << h)-1)).bit_count()) for v in draws]
                assert bias(n, d, h) == F(sum(opposite), len(draws))
                for m in range(1, 5):
                    exact = sum(opposite.count(i)**m for i in (1, -1))
                    assert constant(m, bias(n, d, h)) == F(exact, len(draws)**m)
            assert regular(n, d, 4) <= planted(n, d, 1, 4)


if __name__ == "__main__":
    small()
    assert max(abs(bias(16, 2, h)) for h in range(1, 16)) == F(3, 4)
    for m in (128, 160, 192, 224, 256):
        p, q = planted(16, 2, 8, m), regular(128, 16, m)
        print(f"m={m} planted={float(p):.12g} regular={float(q):.12g}")
    assert p < F(4, 10**10) and q < F(2, 10**13)
