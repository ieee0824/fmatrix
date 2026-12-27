"""TWO_GROUPS.md の検算。列挙は整数の個数パラメーターだけ。"""
from math import comb


def ceildiv(x, y):
    return -(-x//y)


def halves():
    a = 1
    for n in range(7, 12):
        a = ceildiv(n*a, n-3)
    assert a == 13
    lower = []
    for t in range(512-2*a+1):
        j, r = divmod(t, 110)
        mixed = (110-r)*comb(11-j, 4)+r*comb(10-j, 4)
        both = 152*max(t-334, 0)
        lower.append(mixed+both)
    assert min(lower) == 7560 and lower.index(7560) == 334
    assert ceildiv(min(lower), 256) == 30
    print('混成の必要行数と必要枠', min(lower), ceildiv(min(lower), 256))
    totals, only_mixed = [], []
    for n in range(3, 12):
        m = 22-n
        pure = max(comb(m, 3)-512, 0)
        mixed = (n-3)*comb(m, 2)+(m-3)*comb(n, 2)
        if n == 3:
            mixed = 3*ceildiv(19**2-4*19, 8)
        only_mixed.append(mixed)
        totals.append(pure+mixed)
    assert totals[:3] == [565, 547, 580]
    assert min(only_mixed[3:]) == 555
    assert totals[3:] == [603, 672, 763, 828, 867, 880]
    print('純粋型だけを使ったときの反対窓の下限、3+19から11+11', totals)


def route():
    # E≤limit の仮定で必要な B の下限を17→19→21点と移す。
    # n=19では3Lを超える b に式を使わず、下限をそのまま打ち切る。
    first = ceildiv(comb(17, 6), 256)
    assert first == 49
    for limit in range(300):
        low = first
        for n in (19, 21):
            for upper in range(low, min(256, 3*low)+1):
                bound2 = (2*upper*(256-9*(n-3))
                          +(6*comb(n, 2)-3*256+limit)*(upper-low))
                if bound2 >= 2*comb(n, 6):
                    break
            else:
                upper += 1
            low = upper
            if limit == 0:
                assert low == (139 if n == 19 else 257)
        if low <= 256:
            assert limit == 16
            print('21点の行を1群で処理する場合の各側の次数6超過の下限', limit)
            return
    raise AssertionError('検査範囲外')


if __name__ == '__main__':
    halves()
    route()
