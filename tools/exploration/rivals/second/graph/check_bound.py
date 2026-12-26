"""11,237 件下限の有限な算術部分を検算する。グラフの全探索はしない。"""
from fractions import Fraction as F
from itertools import combinations_with_replacement, product
from math import ceil


def check_capacity():
    # 残り14点を3トリプル以下に収められるかを整数集合で直接調べる。
    # 状態は (選択点数, 区画ごとに3で割った商の和)。
    # 各容量を14まで切り詰めても14点の可否は変化しない。
    # 3区画版は上限22を保つ必要があるので、容量をそのまま列挙する。
    for h, limit in ((3, 24), (4, 15)):
        # 失敗する容量は下方閉包。和が limit+1 の境界だけで十分。
        for caps in combinations_with_replacement(range(1, 23), h):
            if sum(caps) != limit + 1:
                continue
            states = {(0, 0)}
            for c in caps:
                states = {(n + k, t + k // 3) for n, t in states
                          for k in range(1 + min(c, 14 - n))
                          if t + k // 3 <= 3}
            assert any(n == 14 for n, t in states), caps

    # 最少非隣接数 b が2以上のときの残りの容量
    for caps in combinations_with_replacement(range(2, 7), 5):
        if caps[-2] >= 5:
            continue
        assert sum(caps) <= 22 and caps[0] <= 4


def check_mixing():
    # (3) を 42*44 倍する。p は補完した端点の個数、o は省いた単独数。
    # 右辺の R は補完後次数和。補完前の下限だけで場合分けする。
    for a, m, p, o in product((21, 22), range(2), range(3), range(3)):
        r_min = max(42 + 21*m, 42 + 71*o) + p
        rows = [(r_min, 44, 0)] if not m else [
            (r_min, 3*44, 0),
            (max(r_min, 82), 2*44, 120),
            (max(r_min, 91), 44, 160),
        ]
        for start, base, knee in rows:
            for r in range(start, 2*(128-a) + 1):
                lam = base + max(0, knee-r)
                lhs = ((a-1)*(17*(lam-44)-42*44*m) + 8*44*(r-42))
                rhs = 44*(42*o + 8*p)
                assert lhs >= rhs, (a, m, p, o, r, base, knee)
    assert F(25,84) - F(4,21) == F(3,28)


def check_payments():
    for b in range(5):
        minimum = 0 if b == 0 else 20 if b == 1 else 63+b
        for e in range(minimum, 87):
            lhs = F(3,28)*e + F(4,21)*(b > 0) - b
            rhs = (e + F(11,5)*min(e,20))/48
            assert lhs >= rhs, (b, e)
    for l, m in combinations_with_replacement(range(1, 23), 2):
        extra = 44 if l == m == 22 else 0
        for u in range(21):
            bound = l*u+(m-1)*(20-u)
            assert 10*l*m <= 11*bound + 10*(1+extra), (l, m, u)
    assert 2*(2688 - 1344 - 15) == 2658
    total = 9830 + 1344 + 18*F(17,42) + F(2658,48)
    assert total == 11236 + F(37,56)
    assert ceil(total) == 11237
    assert 8*ceil(total) == 89896
    print("混合不等式・補完・行先往復・容量を照合。整数下限", ceil(total))


if __name__ == "__main__":
    check_capacity()
    check_mixing()
    check_payments()
