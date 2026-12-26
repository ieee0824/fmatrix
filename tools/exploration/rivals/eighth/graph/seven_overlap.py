"""7色の13異色型を固定したときの重複下界。点別には選ばず色型で採否を決める。
純色・同色対の型を省くかどうかも別に判定。Python 3.8以上。
"""
from itertools import combinations, combinations_with_replacement, product
from math import comb, prod
from sevenguard import X, U, T


def rows(size):
    labels = X+U+T
    idx = {t: i for i, t in enumerate(labels)}
    constraints = set()
    for arr in combinations_with_replacement('0123456', 6):
        if any(arr.count(c) > size[int(c)] for c in set(arr)):
            continue
        choices = set()
        for i, j in combinations(range(1, 6), 2):
            a = ''.join(arr[z] for z in (0, i, j))
            b = ''.join(arr[z] for z in range(1, 6) if z not in (i, j))
            if a in idx and b in idx:
                choices.add(tuple(sorted((idx[a], idx[b]))))
        assert choices
        constraints.add(tuple(sorted(choices)))
    return constraints


def orientations():
    # 7個の異色6点の行が要求する逆向きを全て列挙。
    # A,B,C,D,E,F,G,H,I,J,K,L,M は X の順。
    opposite = [(a, b) for a, b in product((1, 2, 3), repeat=2) if a | b == 3]
    for (a, h), (b, k), (c, j), (e, i), (f, l) in product(opposite, repeat=5):
        # 左右の交換で最初の相異なる側を1にする。
        if next((v for v in (a, h, b, k, c, j, e, i, f, l) if v < 3), 1) == 2:
            continue
        for d, g, m in product((1, 2, 3), repeat=3):
            if e | g != 3 or (d | m != 3 and g | k != 3):
                continue
            yield (a,b,c,d,e,f,g,h,i,j,k,l,m)


def run(large=2):
    sizes = [3]*7
    sizes[large] = 4
    labels = X+U+T
    weights = [prod(comb(sizes[int(i)], t.count(i)) for i in set(t)) for t in labels]
    # 型の重みと、強制された相手の集合を部分集合ごとに事前計算。
    hard = [0]*13
    conditional = {}
    must = (1 << 13)-1
    for pairs in rows(sizes):
        shared = (1 << len(labels))-1
        for a, b in pairs:
            shared &= (1 << a) | (1 << b)
        must |= shared
        rest = [(a, b) for a, b in pairs if b >= 13]
        if len(rest) != 1 or rest[0][0] >= 13:
            continue
        a, b = rest[0]
        alt = tuple((i, j) for i, j in pairs if j < 13)
        if not alt:
            hard[a] |= 1 << b
        else:
            conditional[a, alt] = conditional.get((a, alt), 0) | (1 << b)
    forcing = [0]*(1 << 13)
    xcost = [0]*(1 << 13)
    for mask in range(1, 1 << 13):
        low = mask & -mask
        i = low.bit_length()-1
        forcing[mask] = forcing[mask-low] | hard[i]
        xcost[mask] = xcost[mask-low]+weights[i]
    bytecost = [[sum(weights[i+j] for j in range(8) if i+j < len(labels) and (b >> j) & 1)
                 for b in range(256)] for i in range(0, len(labels), 8)]
    def cost(bits):
        return sum(tab[(bits >> (8*i)) & 255] for i, tab in enumerate(bytecost))
    fixed = cost(must)
    full = sum(weights)
    extra = [(a, alt, y) for (a, alt), y in conditional.items()]
    best = [10**6]*2
    stat = [0, 0, 0]
    for orient in orientations():
        stat[0] += 1
        pure1 = sum(1 << i for i, v in enumerate(orient) if v == 1)
        pure2 = sum(1 << i for i, v in enumerate(orient) if v == 2)
        dup = 8191 ^ pure1 ^ pure2
        left, right = forcing[pure2], forcing[pure1]
        lower = xcost[dup]+cost(left & right)
        if fixed+lower > 1024 and full+lower >= best[0] and fixed+lower >= best[1]:
            continue
        if full+lower <= 1024:
            stat[1] += 1
        for a, alt, y in extra:
            if orient[a] == 3 or any(orient[x] | orient[z] == 3 for x, z in alt):
                continue
            if orient[a] == 1:
                right |= y
            else:
                left |= y
        lower = xcost[dup]+cost(left & right)
        best[0] = min(best[0], full+lower)
        best[1] = min(best[1], cost(must | left | right)+lower)
        if full+lower <= 1024:
            stat[2] += 1
    print('4点色、全型と必須型の費用、各下界、向き候補数', large, full, fixed, best, stat)


if __name__ == '__main__':
    run()
