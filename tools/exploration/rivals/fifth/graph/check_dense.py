"""各区画 K が14点以上なら11,977件、の証明の数値部分を検算。"""
from fractions import Fraction as F
from itertools import combinations_with_replacement, product
from math import ceil


def capacity():
    count = 0
    for a, b, c in combinations_with_replacement(range(1, 23), 3):
        if a+b+c == 16 and b >= 2:
            assert any(i+j+k == 14 and i//3+j//3+k//3 <= 3
                       for i, j, k in product(range(a+1), range(b+1), range(c+1)))
            count += 1
    return count


def endpoints():
    count = 0
    for e in range(87):
        for o in (0, 1):
            if o and e < 71:
                continue
            assert 25*e-148*o >= 0
            if e >= 63:
                assert 25*e-49-148*o >= 1526
            for k in (2, 3):
                if e < 21*(k-1):
                    continue
                for p in range(k+1):
                    cost = 25*e+49*(k-1)-148*(p+o)
                    assert cost >= (278 if k == 2 else 704)
                    count += 1
                    if o and e < 72+p:
                        continue
                    if k == 2 and p == 2 and e < 70:
                        continue
                    assert cost >= 426
    return count


def pairs():
    count = 0
    for w in (20, 21):
        target = 852+48*w
        assert 556+98*w-target == 50*w-296
        assert 278+98*w-target == 50*w-574
        assert 2*1526-98*w >= 0
        for v, h, low in ((140, 4, 42), (144, 5, 42), (144, 6, 148)):
            for q in range(low, 173):
                cost44 = 44*(25*q+98-148*h-50*w)+98*w*max(0, v-q)
                assert cost44 >= 44*target, (w, v, h, q)
                count += 1
    return count


def group():
    count = 0
    for a in (21, 22):
        w = a-1
        for j in range(14, a+1):
            for missing in range(j*(j-1)//2+1):
                surplus = ((50*w-574)*j*(a-j)+(50*w-296)*(j*(j-1)//2-missing)
                           -(852+48*w)*(a-j)*(a-j-1)//2)
                assert surplus >= 0, (a, j, missing)
                count += 1
    return count


if __name__ == '__main__':
    print('capacity, endpoints, pairs, group', capacity(), endpoints(), pairs(), group())
    result = F(11174)+18*F(49, 74)
    for a in (21, 21, 21, 21, 22, 22):
        result += F(a*(852+48*(a-1)), 296)
    assert result == 11976 + F(46, 74)
    assert ceil(result) == 11977
    print('bound', result, ceil(result))
