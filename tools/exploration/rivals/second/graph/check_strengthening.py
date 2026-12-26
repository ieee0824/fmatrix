"""式 (7) の必要条件による有限照合。係数は84倍して整数で比較する。"""
from fractions import Fraction as F
from itertools import product
from math import ceil


def scaled_rho(e, b):
    return 303*e + 688*(b > 0) - 3612*b


def check_vertex():
    # e>=21 では rho>=409/10 であり、3点条件は自動的に成立する。
    # b=0 を使わない下界は e=21 で打ち切ってよい。
    cost = []
    for e in range(87):
        vals = []
        for b in range(5):
            if e < (0 if b == 0 else 20 if b == 1 else 63+b):
                continue
            val = scaled_rho(e, b)
            assert 5*val >= 18*84*min(e, 10)
            if e >= 11 or b > 0:
                assert 3*val >= 112*84
            if e >= 21:
                assert 10*val >= 409*84
            vals.append(val)
        cost.append(min(vals))
    # b=1 が初めて使える e=20 で実際に費用が下がる。後の判定は
    # e の下限しか与えないので、e 以上の全候補から最小値を採る。
    assert cost[19] > cost[20] == 3136
    lower = [min(cost[e:]) for e in range(22)]
    assert lower == sorted(lower)
    assert lower[11:21] == [3136]*10
    assert lower[21] == 3439
    return lower


def check_pairs(cost):
    checked = 0
    # 両側とも21を超える最小値は21まで下げた方が弱い条件になる。
    # u>=11 または u,v<=10 にそろえ、前者では B の全点採否を区別する。
    for u, v in product(range(22), repeat=2):
        if u < 11 <= v:
            continue
        u2, v2 = max(u, 21-u-v), max(v, 21-u-v)
        for l in range(1, 23):
            left = cost[u] + (l-1)*cost[u2]
            for m in range(1, 23):
                right = cost[v] + (m-1)*cost[v2]
                # A のサイズが22の場合の追加 m はここでは使わない。
                needed = 84*(2*l*m-2)
                if m <= 20 or (u <= 10 and v <= 10):
                    assert left + right >= needed - 168*l*(m == 22), (u,v,l,m)
                else:
                    if m == 21:  # B が22点で Y が全体でない場合
                        assert left + right >= needed - 168*l, (u,v,l,m)
                    # ここからは Y=B。m=22 なら A→B の l 点を課金。
                    needed -= 168*l*(m == 22)
                    # Y の全員で b=0 なら X も全員で b=0。
                    all_full = 303*(u+(l-1)*u2+v+(m-1)*v2)
                    # Y の少なくとも1点で b>0。最小点以外に置いた方が
                    # 増分が小さくなるので、後者だけを調べれば十分。
                    has_hole = left + right + max(0, 3136-cost[v2])
                    assert min(all_full, has_hole) >= needed, (u,v,l,m)
                checked += 1
    return checked


def negative_control():
    # 区画全体の条件を外した数値上の反例。
    ex = [20]*21
    ey = [0]+[1]*20
    assert min(ex)+sum(sorted(ey)[:2]) >= 21
    assert min(ey)+sum(sorted(ex)[:2]) >= 21
    lhs = sum(scaled_rho(e, 1) for e in ex) + sum(scaled_rho(e, 0) for e in ey)
    assert F(lhs, 84) == 856 + F(1, 7) < 880
    # 実際には Y=B で全点 b=0 のため X 内でも b=0 が必要になる。
    restored = sum(scaled_rho(e, 0) for e in ex+ey)
    assert restored >= 84*880


if __name__ == "__main__":
    count = check_pairs(check_vertex())
    negative_control()
    bound = 9830+1344+18*F(17,42)+F(2658,43)
    assert bound == 11243 + F(30,301)
    assert ceil(bound) == 11244
    assert ceil(bound)*8 == 89952
    print("式 (7) のサイズ・次数下限", count, "通り、反例と復元を照合。下限", ceil(bound))
