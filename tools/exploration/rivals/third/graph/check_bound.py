"""第3戦。グラフ自体ではなく、証明に必要な局所不等式を整数または有理数で検査。"""
from fractions import Fraction as F
from itertools import combinations_with_replacement, product
from math import ceil

ALPHA = F(23, 50)
GAMMA = F(9, 200)


def capacity_check():
    # 共通非隣接点の14点から3トリプル以下になる選び方を作れるか。
    # 容量の各上限を増やしても成功は保たれるので、境界だけを調べる。
    n = 0
    for h, boundary in ((3, 18), (4, 16), (5, 16)):
        for caps in combinations_with_replacement(range(1, boundary+1), h):
            if sum(caps) != boundary or (h == 3 and caps[1] == 1):
                continue
            states = {(0, 0)}
            for cap in caps:
                states = {(a+i, t+i//3) for a, t in states
                          for i in range(min(14-a, cap)+1) if t+i//3 <= 3}
            assert any(a == 14 for a, _ in states), caps
            n += 1
    return n


def check_ordinary():
    # スコアは1000倍。種別 L は行先あり、H は補完前に全区画に2穴以上。
    states = []
    for e in range(87):
        for p, o in product(range(2), repeat=2):
            if e >= max(20*p, 71*o):
                states.append(('L', e, p, o, 225*e-99*min(e, 20)-1000*(p+o)))
        if e >= 63:
            for o in range(1+int(e >= 71)):
                states.append(('H', e, 0, o, 225*e-2120-1000*o))
    n = 0
    for first, second in combinations_with_replacement(states, 2):
        kind, e1, p1, o1, s1 = first
        other, e2, p2, o2, s2 = second
        high = int(kind == 'H') + int(other == 'H')
        if high == 2:
            # 非欠損の H 同士は λ>=0 だけで十分。
            assert s1+s2 >= 21*460
            continue
        score = s1+s2-1400*high
        assert score >= 0  # 非欠損
        t = e1+e2
        if t < 21+p1+p2 or (o1 and e1 < 72) or (o2 and e2 < 72):
            continue
        # h<=2 で λ>=3。以下は 1000*22 倍。
        assert 22*score >= 21*(22000-10120*2), (first,second)
        if t >= 40:  # h=3
            knee = 100 if o1+o2 else 80
            need = 22000 - 10120 - 230*max(0, knee-t)
            assert 22*score >= max(0,21*need), (first,second,'h3')
        if t >= 49:  # h=4
            knee = 134 if high else 140
            need = 22000 - 230*max(0, knee-t)
            assert 22*score >= max(0,21*need), (first,second,'h4')
        n += 1
    return n


def charge(d, b, k):
    return ALPHA*F((b-d)**2, 4*b) + GAMMA*d*max(0, F(k-b, b))


def check_high():
    # 非辺次数 d=1..6、相手側次数 b=1..22、区画内 H 個数 k。
    # 実際の最小値を全 k で取り、下記の直線による評価と二重に照合。
    minimum = {(d, k): min(charge(d, b, k) for b in range(1, 23))
               for d, k in product(range(1, 7), range(1, 23))}
    for d, k in minimum:
        linear = max(0, F(k-8, 14)) * (F(425, 1000)+F(11*d, 1000))
        assert minimum[d, k] >= linear, (d,k,minimum[d,k],linear)
    n = 0
    for ds in combinations_with_replacement(range(1, 7), 5):
        p = sum(ds)
        if p > 22:
            continue
        # H 同士の欠損に接する頂点で単独を省けるのは p<=13 のときだけ。
        omitted = int(p <= 13)
        B = max(0, F(225*p-1675,1000)+omitted - F(966,100)*max(0,F(p-15,12)))
        assert B <= F(9,4)
        assert B <= F(2125+11*p,1000)
        for k in range(1,23):
            points = sum(minimum[d,k] for d in ds)
            assert 21*points + F(7,5)*(22-k) >= (k-1)*B, (ds,k,B,points)
            # a=21 のとき H-L の相手が1点減るので別に照合。
            if k <= 21:
                assert 21*points + F(7,5)*(21-k) >= (k-1)*B, (ds,k,B,points)
            n += 1
    return n


def check_reciprocal():
    for l,m in combinations_with_replacement(range(1,23),2):
        j = 44 if l == m == 22 else 0
        for u in range(21):
            assert 10*l*m <= 11*(l*u+(m-1)*(20-u))+10*(1+j)


if __name__ == '__main__':
    print('容量境界', capacity_check())
    print('低次数を含む内部点対', check_ordinary())
    print('高次数の5区画の分布と区画内人数', check_high())
    check_reciprocal()
    bound = 9830+1344+18*ALPHA+2658*GAMMA
    assert bound == F(1130189,100)
    assert ceil(bound) == 11302
    print('整数下限', ceil(bound), '表', 8*ceil(bound), 'B')
