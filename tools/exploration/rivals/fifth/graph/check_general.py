"""GENERAL.md の数値不等式を検算。小数は原則1000倍する。"""
from fractions import Fraction as F
from itertools import combinations_with_replacement
from math import ceil


def mixing():
    count = 0
    for q in range(2, 22):
        for n in range(1, 23-q):
            for t in range(1, 23):
                assert 225*(n*q**3+max(0, 2*t-q-q*q)**2) >= 55*n*t*q*q
                count += 1
    return count


def vertices():
    result = []
    for e in range(87):
        for o in range(1+int(e >= 71)):
            if e >= 63:
                assert 165*e-4845-1000*o >= 5550
            assert 220*max(0, e-1-21)-1000*o >= 0
            for k in (2, 3):
                if e < 21*(k-1):
                    continue
                for p in range(k+1):
                    assert 165*e-4620+225*(k-1)-1000*(p+o) >= -3000
                    if o and e < 72+p:
                        continue
                    if k == 2 and p == 2 and e < 70:
                        continue
                    if k == 2:
                        assert 275*e-1000*(p+o) >= 275*21-1000
                    result.append((k, e, p, o))
    return result


def summarized_pairs():
    states = vertices()
    result = set()
    for x, y in combinations_with_replacement(states, 2):
        k, q, p, o = tuple(i+j for i, j in zip(x, y))
        b = k-4
        delta = q-42-21*b
        assert delta >= 0
        assert 25*(p+o-2-2*b) <= delta
        if delta < 30:
            assert o == 0 and p <= 2+2*b
        if b == 0 and delta < 49:
            assert p+o <= 2
        if p+o == 6 and b == 0:
            assert q >= 148
        result.add((b, q, p, o))
    return result


# 各区間で実現可能な最大流入を使う。3区画全被覆なら z の下限からも制限を受ける。
LOW = ((24, 900), (27, 570), (31, 405))
HIGH = ((32, 34, 300, 2), (35, 36, 640, 5), (37, 38, 1080, 8),
        (39, 70, 1260, 9), (71, 107, 1920, 13))


def pair_costs():
    states = summarized_pairs()
    counts = [0, 0, 0]
    intervals = ((0, 24, 900), (25, 27, 570), (28, 31, 405))
    for low, t, d in intervals + tuple((lo, hi, loss) for lo, hi, loss, _ in HIGH):
        for b, q, p, o in states:
            delta = q-42-21*b
            z = max(0, 42+q-2*t)
            min_z3 = max(0, 84-q+(2*p if delta <= 18 else 0))
            max_t3 = min(t, (42+q-min_z3)//2)
            z3 = 42+q-2*max_t3
            c3 = 165*q-10890+225*b-1000*(p+o)+110*z3
            if t <= 31:
                needed = ((4*d if delta >= 21 else -d), 460, 0)[b]
            else:
                needed = -d
            if max_t3 >= low:
                assert c3 >= needed, ('3', t, b, q, p, o, c3, needed)
                counts[0] += 1
            if b or q < 82:
                continue
            # 全被覆が2区画、λ≥3 の場合。q≥82 は和集合の下限。
            c2 = 165*q-10890-1000*(p+o)+110*z
            assert c2 >= (4*d if t <= 31 else 0), ('2a', t, q, p, o, c2)
            counts[1] += 1
            if q < 91:
                continue
            # 全被覆が2区画、λ<3 の場合。共通非隣接点は15以下。
            v = 144 if o else 140
            cost44 = (44*(165*q-8790-1000*(p+o)+110*z)
                      + min(w*(-550*44+450*max(0, v-q)) for w in (20, 21)))
            threshold = 5000 if t <= 31 else (0 if t <= 70 else -1920)
            assert cost44 >= 44*threshold, ('2b', t, q, p, o, cost44)
            counts[2] += 1
    return len(states), counts


def recovery():
    small = large = 0
    for a in (21, 22):
        for n in range(a+1):
            for _, d in LOW:
                assert d*n*(16-n) <= 8*460*n*(a-n)
                small += 1
        for lo, hi, d, cutoff in HIGH:
            assert 150*cutoff >= d
            for t in range(lo, min(hi, 128-a)+1):
                for ell in range(a+1):
                    j = a-ell
                    have = 150*ell*j+220*max(0, 11*(t-22)-22*ell)
                    assert have >= d*j, (a, t, ell, have, d*j)
                    large += 1
    return small, large


if __name__ == '__main__':
    print('混在', mixing())
    print('集約後の状態と各分岐の検算回数', pair_costs())
    print('流入数ごとの回収', recovery())
    result = F(11174)+18*F(45, 100)+2658*F(11, 100)
    assert result == F(1147448, 100) and ceil(result) == 11475
    print(result, ceil(result), ceil(result)*8)
