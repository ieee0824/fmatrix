"""2区画を補完する論法の有限部分。グラフそのものを全探索しない。"""
from fractions import Fraction as F
from itertools import combinations_with_replacement
from math import ceil


def check_capacities():
    count = 0
    for ds in combinations_with_replacement(range(23),5):
        # d は区画外5区画での非隣接点数、各区画サイズは21か22。
        lo = max(106-sum(ds),sum(max(0,21-d) for d in ds))
        if ds[0] and ds[1] >= 2:
            if ds[-1] >= 8 or ds[-2] >= 5:
                continue  # 1,2,2,2,8 または 1,2,2,5,5 で x が孤立
            if ds[0] >= 2 and ds[-1] >= 7:
                continue  # 7,2,2,2,2
            assert lo >= 84, ds
        if ds[1] >= 2:
            continue  # 内部欠損なら 2,2,2,2,6 で失敗
        if ds[0]:
            if ds[2] >= 2 and ds[-1] >= 8:
                continue  # 内部欠損なら 1,1,2,2,8 で失敗
            assert lo >= 60, ds
        assert lo + ds[0] + ds[1] >= 42
        count += 1
    return count


def check_local():
    # 全て562倍。alpha=121/281, gamma=25/281, (1-alpha)/2-gamma=55/281。
    gaps = []
    states = 0
    for e in range(87):
        o = int(e >= 71)
        low = 110*e - 562*o - 110*min(e,20)
        assert low >= 0
        if e >= 63:
            high = 110*e - 2221 - 562*o
            assert 2*high >= 21*242
        if e < 21:
            continue
        for p in range(3):
            s = 110*e - 1979 - 562*(p+o)
            assert s >= -800 and 2*s+20*242 >= 0
            if e < 41 and p == 2:
                continue
            for omitted in range(1+int(e>=72)):
                gaps.append((e, p, omitted, 110*e-1979-562*(p+omitted)))
    least = [None,None,None]
    for x,y in combinations_with_replacement(gaps,2):
        q = x[0]+y[0]
        for a in (21,22):
            v = 44*(x[3]+y[3])
            at_least_three = v + (a-1)*(2*242-562)*44
            knee = 144 if x[2]+y[2] else 122
            lam44 = 88+max(0,knee-q)
            # 1. 異なる2行先。2. 同じ2行先で h<=2。3. 同じ2行先で h=3。
            tests = [at_least_three + 44*50*max(0,84-q),
                     at_least_three + 44*50*max(0,84-q) if q>=63 else None,
                     v+(a-1)*(242*(lam44-44)-562*44) if q>=80 else None]
            for i,val in enumerate(tests):
                if val is None:
                    continue
                assert val >= 0, (i,x,y,a,val)
                states += 1
                if least[i] is None or val < least[i][0]:
                    least[i] = (val,x,y,a)
    return states, [(F(v,44*562),x[:3],y[:3],a) for v,x,y,a in least]


def check_reciprocal():
    for l,m in combinations_with_replacement(range(1,23),2):
        j = 44 if l == m == 22 else 0
        for u in range(21):
            assert 10*l*m <= 11*(l*u+(m-1)*(20-u))+10*(1+j)


if __name__ == '__main__':
    print('容量',check_capacities(), '内部欠損', check_local())
    check_reciprocal()
    total = 9830+1344+18*F(121,281)+2658*F(25,281)
    assert total == 11418 + F(64,281)
    print('下限',ceil(total),8*ceil(total),'B')
