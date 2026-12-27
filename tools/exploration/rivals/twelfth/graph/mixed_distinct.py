"""各11点の任意の二分割で、Sに必要な相異なる混成三つ組の個数を調べる。

候補を組合せ列挙する代わりに、a,b,u,v の件数だけを確認する。
標準では相異なる30件以下の可能性を検査する。
"""
from argparse import ArgumentParser
from math import comb


def ceildiv(x, y):
    return -(-x//y)


def minimum(q, r):
    """55本の点対に添点を合計 q 件以下置き、各点対で欠ける r 点行の下限。"""
    d, b = divmod(q, 55)
    return (55-b)*comb(11-d, r)+b*comb(10-d, r)


F = [minimum(q, 4) for q in range(540)]
LINES = [(j, comb(10-j, 3), comb(10-j, 2), 55*comb(11-j, 4))
         for j in range(1, 8)]


def unavailable(total, left, upper):
    # 添点が j に満たない分の総和の上限 D_j。指定した2点に触れる19対、
    # または指定した1点に触れる10対が持つTの添点数を下から抑える。
    pair = single = 0
    for j, slope, price, const in LINES:
        d = (upper-const+slope*(total-55*j)) // price
        assert d >= 0
        pair = max(pair, 19*j-d-left)
        single = max(single, 10*j-d-left)
    return pair, single


def possible(a, b, u, v):
    x, y = a+u, b+v
    # S側XXYの各1件と同じ型のTを組める件数を p、逆方向を q とする。
    p, q = u, v
    missing = 152*max(0, u+v-334)
    if missing > a*v+b*u:
        return False
    while True:
        if F[x] > b*q or F[y] > a*p:
            return False
        dx, sx = unavailable(x, a, b*q)
        dy, sy = unavailable(y, b, a*p)
        if missing > a*max(0, v-sy)+b*max(0, u-sx):
            return False
        np = max(0, u-dx)
        nq = max(0, v-dy)
        assert np <= p and nq <= q
        if (np, nq) == (p, q):
            return True
        p, q = np, nq


def test(m):
    # Sの混成がm件より少ない場合には仮にm件まで追加する。群やアドレスの
    # 条件はこの緩和では使わない。Tの制約だけはそのままである。
    lo = ceildiv(19250-35*m, 35+m)
    hi = min(486, (31518+35*m)//(117-m))
    ordered = tested = 0
    alive = None
    for a in range((m+1)//2, m+1):
        b = m-a
        for t in range(lo, hi+1):
            for u in range(t+1):
                ordered += 1
                v = t-u
                if F[a+u] > b*v or F[b+v] > a*u:
                    continue
                tested += 1
                if possible(a, b, u, v):
                    alive = (a, b, u, v)
                    return alive, ordered, tested
    return alive, ordered, tested


if __name__ == '__main__':
    parser = ArgumentParser()
    parser.add_argument('maxima', type=int, nargs='*', default=[30])
    args = parser.parse_args()
    for j, slope, price, const in LINES:
        for h in range(12):
            assert comb(11-h, 4) >= const//55-slope*(h-j)+price*max(0, j-h)
    for m in args.maxima:
        assert 0 <= m <= 50
        result, count, final = test(m)
        print('混成S仮定、算術候補数、精査数、最初の残例（構成ではない）',
              m, count, final, result)
