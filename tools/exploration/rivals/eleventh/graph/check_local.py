"""LOCAL.md の小さな整数検査。22点の族の探索は行わない。"""
from itertools import combinations
from math import comb


def cut_bound(n, b, lower, excess, deficit=0):
    """(5) の右辺を6倍する。"""
    return (b * (6*comb(n, 2)-27*(n-3)+2*excess)
            + deficit*(b-3*lower))


def induction():
    assert comb(22, 6) == 74613
    assert 32 * (comb(14, 2)+5//3) < comb(14, 6)
    lower = 33
    for n, last in ((16, 70), (18, 212), (20, 336)):
        assert last <= 3*lower
        assert cut_bound(n, last, lower, 5) < 6*comb(n, 6)
        lower = last+1
    assert lower == 337
    survivors = []
    for excess in range(6):
        for deficit in range(3*comb(22, 2)+1):
            if (deficit-excess) % 3 or deficit+excess < 11:
                continue
            if cut_bound(22, 512, lower, excess, deficit) < 6*comb(22, 6):
                continue
            a = comb(22, 2) + (excess-deficit)//3
            survivors.append((excess, deficit, a))
    assert survivors == [(5, 8, 230)]
    excess, deficit, a = survivors[0]
    remaining = 2*(excess+deficit)-20
    after = a - (126-remaining)//2 + 2
    assert after == 172
    new_deficit = 3*(comb(20, 2)-after)
    assert 354 < 3*213
    assert cut_bound(20, 354, 213, 5, new_deficit) < 6*comb(20, 6)
    last = cut_bound(22, 512, 355, excess, deficit)
    assert last == 6*74612
    print('切断式の残候補と表現数の上限', survivors, last//6)

    # 役割を交換し、Bの基準次数を6、Aの件数上限を256とする。
    assert comb(18, 6) > 60*(2*comb(18, 2)+2//3)
    assert 170 <= 3*61
    assert 170*(3*(380-153)+2) < 3*comb(20, 6)
    assert 256*(2*comb(22, 2)-9*19) == 74496
    assert 256-3*171 == -257
    assert max(512*e-257*d for e in range(3) for d in range(1387)
               if (d-e) % 3 == 0) == 510 < 6*(74613-74496)
    print('Bの点対次数が6を超える分の下限', 3)


def rectangles():
    classes = []
    for p in range(7):
        for q in range(7):
            for h in range(max(0, p+q-6), min(p, q)+1):
                if 7*p+4*q-2*h < 17:
                    continue
                assert 2*p+q >= 5
                if 2*p+q == 5:
                    classes.append((p, q, h))
    assert classes == [(0, 5, 0), (1, 3, 0), (1, 3, 1), (2, 1, 0)]
    nums = []
    for n0 in range(19):
        for n1 in range(19-n0):
            n2 = 18-n0-n1
            if n1+2*n2 != 24:
                continue
            # 高々6個の重複点が全て p=1 のときに左辺が最小。
            numerator = n0 + 2*max(0, n1-6) + 4*n2
            assert numerator > 32
            nums.append(numerator)
    assert min(nums) == 36
    print('矩形の点分類と最小重みの分子（分母32）', classes, min(nums))


def coefficients():
    # V=7点で A,B 各1項の場合を全て確認する。相互作用は双線形。
    # 被覆を仮定しない (1) と (4) の等式だけを検査する。
    vertices = frozenset(range(7))
    triples = list(map(frozenset, combinations(vertices, 3)))
    pairs = list(map(frozenset, combinations(vertices, 2)))
    windows = list(map(frozenset, combinations(vertices, 5)))
    total = 0
    for a in triples:
        for b in triples:
            disjoint = int(not a & b)
            weighted = sum((3-int(e <= a))*int(len(e & b) == 1) for e in pairs)
            assert 2*disjoint == 2-9*(7-3)+weighted-2*int(a == b)
            for w in windows:
                # 補対の二つの辺が素であるかを直接照合する。
                lhs = int(disjoint and w <= a | b)
                rhs = (int(a <= w and w-a <= b) + int(b <= w and w-b <= a)
                       - 2*int(a <= w and b <= w and not (w-a) & (w-b)))
                assert lhs == rhs
                total += 1
    print('5点式の係数検査数', total)


if __name__ == '__main__':
    coefficients()
    rectangles()
    induction()
