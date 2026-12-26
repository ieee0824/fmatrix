"""EXCESS.md の整数比較。大きな族や6点行の探索は行わない。"""
from itertools import combinations
from math import comb

from check_local import cut_bound


def ceildiv(a, b):
    return -(-a//b)


def vertex_formula():
    # (8) は一方の三つ組と他方の三つ組の各組に関する恒等式。
    # 項数1ずつに制限した7点の全組で、各点の係数を検算する。
    points = frozenset(range(7))
    triples = list(map(frozenset, combinations(points, 3)))
    total = 0
    for a in triples:
        for b in triples:
            for v in points:
                x = int(v in a)
                q = int(v in b)
                link = int(v in a and a-{v} <= b)
                rhs = ((x-9)*(1-q)
                       + sum((3-int(v in a and u in a))
                             * (int(u in b)-int(u in b and v in b))
                             for u in points-{v})
                       + link-int(v in a and a == b)+q*int(not a & b))
                assert rhs == int(not a & b and v in a | b)
                total += 1
    print('点の表現数の係数検査', total)


def induction():
    assert 93*32 < comb(14, 6)
    low = 33
    for n, last in [(16, 70), (18, 212), (20, 335)]:
        assert last <= 3*low
        assert cut_bound(n, last, low, 6) < 6*comb(n, 6)
        low = last+1
    cases = {}
    for d in range(0, 694, 3):
        if d+6 < 11:
            continue
        w = cut_bound(22, 512, low, 6, d)//6-comb(22, 6)
        if w >= 0:
            cases[d] = (231+(6-d)//3, w)
    assert cases == {6: (231, 411), 9: (230, 163)}
    print('各 D の A 件数と重複上限', cases)


def point_checks():
    assert comb(21, 5) == 20349 and comb(20, 4) == 4845
    # D=9
    Q = (20349+163-18*512)//(141-18-9)
    low = ceildiv(20349-27*512-9*Q-720, 149-27)
    plus = (20349+163-22*512)//(141-22)
    minus = ceildiv(20349-23*512-640, 149-23)
    assert (Q, low, plus, minus) == (99, 41, 77, 63)
    pad = max(Q-plus, minus-low)
    t = 9*plus-6*minus+12*pad//2
    assert pad == 22 and t == 447 and 512*289//2+t+120 == 74551 < 74613

    # D=6
    Q = (20349+411-21*512)//(142-21-3)
    low = ceildiv(20349-24*512-3*Q-660, 148-24)
    normal = ceildiv(20349-23*512-640, 148-23)
    assert (Q, low, normal) == (84, 58, 64)
    assert 3*1536+20*6 == 4728
    Y = [ceildiv(12*8573-4728, 125), ceildiv(11*8573-4728, 125),
         ceildiv(11*8573-4728-Q, 125), ceildiv(9*8573+8061-4728, 124)]
    assert Y == [786, 717, 716, 650]
    assert ceildiv(8061-660, 123) >= 60
    T = [768-Y[0]+Q, 768-Y[1], 768-Y[2], 768-Y[3]-60]
    assert T == [66, 51, 52, 58]
    slack = 74496+max(T)+120-74613
    assert slack == 69

    bounds = []
    for k in range(4):
        limit = normal*2 if k == 0 else normal+low
        capacity = 22 if k == 0 else (30+k)-4-6-(k-1)
        valid = []
        for c in range(21):
            # R_e の下限は s について増加するので、その最小値で試す。
            floor = (4*(512-limit-Q+c-1)+142*c+capacity*(limit-2*c))
            if floor <= 4845+slack:
                valid.append(c)
        bounds.append(max(valid))
    assert bounds == [8, 10, 10, 10]
    final = [T[k]+(6-k)*bounds[0]+k*bounds[k] for k in range(4)]
    assert final == [114, 101, 104, 112]
    assert 74496+max(final) < 74613
    print('T 上限、負の点対の次数上限、必要な117に対する上限', T, bounds, final)


if __name__ == '__main__':
    vertex_formula()
    induction()
    point_checks()
