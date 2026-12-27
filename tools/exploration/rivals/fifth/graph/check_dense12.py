"""DENSE12.md の費用分類と12点条件での余りを有理数で照合する。"""
from fractions import Fraction as F
from math import ceil


def vertices():
    count = 0
    for k in (2, 3):
        for e in range(21*(k-1), 87):
            for p in range(k+1):
                for o in range(1+int(e >= 71)):
                    s = 25*e+49*(k-1)-148*(p+o)
                    assert s >= 278
                    if k == 2 and p == 2 and e < 70:
                        continue
                    if o and e < 72+p:
                        continue
                    assert s >= (426 if k == 2 and e <= 31 else 701)
                    if (k, e, p, o) == (2, 21, 1, 0):
                        assert s == 426
                    else:
                        assert s >= 451
                    count += 1
    return count


def groups():
    count = 0
    bottom = {}
    for a in (21, 22):
        w = a-1
        rho = 50*w-296
        f = 852+48*w
        assert 98*w >= rho
        for j in range(12, a+1):
            m = a-j
            assert 2*(691-278)*m <= rho*(j-1)
            for u in range(j+1):
                c8 = (8*((50*w-426)*j*m-f*m*(m-1)//2+265*(j-u)*m)
                      + 50*w*max(0, u*(u-4)))
                if j == a == 21:
                    continue
                target = (8760 if a == 21 else 3780) if j == 12 else (
                    (8960 if a == 21 else 6048) if j < a else 0)
                assert c8 >= 8*target, (a, j, u, c8, target)
                bottom[a] = min(bottom.get(a, c8), c8)
                count += 1
    for v in range(22):
        assert 500*(21-v)+704*max(0, v-3) >= 9000
        count += 1
    assert bottom == {21: 8*8760, 22: 0}
    return count, bottom


if __name__ == '__main__':
    print('点の分類', vertices())
    print('区画の余りと8倍した最小値', groups())
    bound = 11976 + F(46, 74) + F(4*8760, 148*20)
    assert ceil(bound) == 11989
    print('12点条件', bound, ceil(bound))
