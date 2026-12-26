"""Small arithmetic checks for STABILITY.md sections 4 to 6, no matrix generation."""
from fractions import Fraction as F
from itertools import product
from math import ceil


def check():
    paircases = 0
    for x in (12, 13):
        for d in range(x + 1):
            z = max(0, d - x + 2)
            assert F(d, 2) >= 3 * z
            for p in range(max(0, x - d - 2) + 1):
                if p and z:
                    raise AssertionError()
                if p != 0:
                    continue
                if z:
                    assert F(286, 66) + 3 * z <= d
                    assert 4 + 4 * z <= d
                paircases += 1
    assert 51 * 8**2 + 27 * 7**2 == 4587 > 23 * 199
    assert F(66, 68) + F(2, 75) < 1
    assert F(55, 72) * 76 + F(13, 2) > 64 and F(55, 72) * 54 > 40

    for x in (12, 13):
        for m, t, I in product(range(14), range(x + 1), (0, 1)):
            lower = max(0, m * (x - 1 - t) - I * (x - t))
            assert lower >= max(0, m - I) * max(0, x - 2 - t)
        for k in range(7 * x + 1):
            for q in range(1, 90):
                if q <= 11:
                    assert 11 * k + (x - 2 - 6 - k) * q >= 3 * q
                else:
                    assert max(11 * k, (x - 2) * q - 78 - 2 * k) >= 3 * q
    assert 2 * 489 <= 89 * 11 and 2 * 534 == 89 * 12
    assert 2 * 7 * 286 < 45 * 89
    assert F(61, 63) + F(2, 75) < 1
    assert 2 * 286 <= 11 * 61 and 2 * 366 == 12 * 61
    assert 366 + 366 // 2 == 9 * 61
    for d in range(11):
        for s in range(max(0, d - 8), min(d, 2) + 1):
            for r in (0, 1, 128):
                rhs = 76 * d + s - (d - 1) * d - (2 + 2 * d - s) + 18 * r
                assert rhs == (75 - d) * d + 2 * s - 2 + 18 * r
    print('slot checks', paircases)
    for d in range(11):
        s = max(0, d - 8)
        print('D', d, 'R=0 guaranteed pairs', 2394 + max(32 * d, ceil(F((75 - d) * d + 2 * s - 2, 2))))


if __name__ == '__main__':
    check()
