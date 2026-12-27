"""SHORT.md。式(A)の反例を避ける容量と、混合不等式の整数検算。"""
from itertools import combinations_with_replacement
from math import ceil
from fractions import Fraction as F


def endpoint():
    # 選んだ5区画を、x の非隣接点数の昇順に並べる。
    # 行先候補が d_i=0 のとき、次数下限には2区画分だけで足りる。
    # d_i=1 で 1,1,2,2,8 を取れるかも調べる。
    seen = 0
    for ds in combinations_with_replacement(range(23),5):
        if ds[1] >= 2:
            continue  # 2,2,2,2,6 で失敗
        if ds[0] and ds[2] >= 2 and ds[-1] >= 8:
            continue  # 1,1,2,2,8 で失敗
        assert ds[0] <= 1
        degree_bound = max(106-sum(ds), sum(max(0,21-d) for d in ds))
        assert degree_bound + ds[0] - 21 >= 20 + 20*ds[0], ds
        seen += 1
    return seen


def pair():
    # 単独省略 o、補完 p、辺数余剰 e の全許容範囲。s を1万倍。
    states = []
    for e in range(87):
        for p in range(2):
            for o in range(2):
                if e < max(20*p,71*o):
                    continue
                s = 2425*e - 1210*min(e,20) - 10000*(p+o)
                assert s >= 0
                if e >= max(20+20*p,72*o):
                    states.append((e,s))
        if e >= 63:
            assert 2425*e-25125-10000 >= 110000
    n = 0
    for (x,sx),(y,sy) in combinations_with_replacement(states,2):
        q = x+y
        # 44*1万倍。λ の下限から必要額の上限を計算する。
        bounds = [21*44*1900,
                  21*(44*5950-4050*max(0,80-q))]
        if q >= 49:
            bounds.append(21*(44*10000-4050*max(0,140-q)))
        assert 44*(sx+sy) >= max(bounds), (x,y,sx,sy,bounds)
        n += 1
    return n


def example():
    # 第3節の反例。残り10点を x,y の個数、共通の非隣接点数、
    # その他の数に分ける。特別な点は全て種類2の相手が必要。
    def match(special, banned, other):
        if special == 0:
            return (banned + other) % 2 == 0
        return other > 0 and match(special - 1, banned, other - 1)

    for special in range(3):
        for banned in range(6):
            assert match(special, banned, 10-special-banned)
    assert not match(2, 7, 1)


if __name__ == '__main__':
    example()
    print('端点の容量',endpoint(),'欠損端点の組',pair())
    bound = 9830+1344+18*F(405,1000)+2658*F(55,1000)
    assert bound == F(1132748,100) and ceil(bound)*8 == 90624
    print('整数下限',ceil(bound))
