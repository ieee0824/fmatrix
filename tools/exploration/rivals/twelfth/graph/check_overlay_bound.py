"""W4のS側だけを読み、重なった窓の物理下限を整数で検査する。

python3 -B check_overlay_bound.py /path/to/witness.py
浮動小数点は重み候補の生成だけに使う。検査は整数演算のみ。
--steps 0 では簡単な閉形式の下限のみを使う。
"""
from argparse import ArgumentParser
from ast import parse, Assign, Name, Call, literal_eval
from collections import Counter, defaultdict
from itertools import combinations
from math import floor
from pathlib import Path


def ceildiv(x, y):
    return -(-x//y)


def masks(k):
    return [sum(1 << i for i in choose) for choose in combinations(range(11), k)]


def read_w4(path):
    # 対象コードを実行せず W4 のリテラルだけを読む。
    tree = parse(Path(path).read_text(encoding='utf8'))
    for stmt in tree.body:
        if (isinstance(stmt, Assign) and isinstance(stmt.targets[0], Name)
                and stmt.targets[0].id == 'W4' and isinstance(stmt.value, Call)):
            w = {kw.arg: literal_eval(kw.value) for kw in stmt.value.keywords
                 if kw.arg in ('one', 'two', 'sides')}
            break
    else:
        raise ValueError('W4 = dict(...) が見つからない')
    sides = [set(group) for group in w['sides']]
    assert len(sides) == 4 and all(len(s) == 64 for s in sides)
    assert set.union(*sides) == set(masks(3))
    assert len(w['one']) == len(w['two']) == 4
    for k, key in enumerate(('one', 'two'), 1):
        assert all(len(set(t)) == len(t) and set(t) <= set(masks(k))
                   for t in w[key])
    mixed = 2*sum(55*len(a)+11*len(b) for a, b in zip(w['one'], w['two']))
    assert mixed == 1210
    n = Counter(sum(1 << i for i in range(4) if x in sides[i]) for x in masks(3))
    assert not n[0] and sum(n.values()) == 165
    assert all(sum(n[m] for m in n if m >> i & 1) == 64 for i in range(4))
    return sides, n, mixed


def mixed_cover(sides, k):
    """混成型を変更しても通る下限。1点または2点を残す場合を独立に検査する。"""
    use = defaultdict(list)
    cols = {}
    for g, triples in enumerate(sides):
        for e in masks(k):
            col = g, e
            cols[col] = [x | e for x in triples if not x & e]
            for z in cols[col]:
                use[z].append(col)
    assert set(use) == set(masks(3+k))
    scale = 100000
    weight = {z: scale // max(len(cols[c]) for c in use[z]) for z in use}
    slack = {c: scale-sum(weight[z] for z in col) for c, col in cols.items()}
    for z in sorted(use, key=lambda z: (len(use[z]), z)):
        gain = min(slack[c] for c in use[z])
        weight[z] += gain
        for c in use[z]:
            slack[c] -= gain
    assert all(v >= 0 for v in weight.values())
    assert all(sum(weight[z] for z in col) <= scale for col in cols.values())
    return max((8, 10)[k-1], ceildiv(sum(weight.values()), scale))


def candidate(A, rhs, cost, limit):
    """辞書式のピボット。途中で止めても後続の整数検査に影響しない。"""
    m, n = len(A), len(cost)
    basic = list(range(n, n+m))
    free = list(range(n))
    C = [[float(x) for x in row] for row in A]
    d = list(map(float, rhs))
    c = list(map(float, cost))
    eps = 1e-8
    steps = 0
    for _ in range(limit):
        choices = [j for j in range(n) if c[j] > eps]
        if not choices:
            break
        if steps < n:
            q = max(choices, key=c.__getitem__)
        else:
            q = min(choices, key=free.__getitem__)
        ratios = [(max(0.0, d[i])/C[i][q], basic[i], i) for i in range(m)
                  if C[i][q] > eps]
        if not ratios:
            break
        p = min(ratios)[2]
        pivot = C[p][q]
        C[p][q] = 1.0
        row = [v/pivot for v in C[p]]
        C[p] = row
        d[p] /= pivot
        for i in range(m):
            if i == p or abs(C[i][q]) < eps:
                continue
            mul = C[i][q]
            C[i][q] = 0.0
            C[i] = [a-mul*b for a, b in zip(C[i], row)]
            d[i] -= mul*d[p]
        mul = c[q]
        c[q] = 0.0
        c = [a-mul*b for a, b in zip(c, row)]
        basic[p], free[q] = free[q], basic[p]
        steps += 1
    result = [0.0]*n
    for i, col in enumerate(basic):
        if col < n:
            result[col] = d[i]
    return result, steps


def packed(n, limit):
    support = sorted(n)
    pairs = [(m, u) for m in support for u in support if m <= u]
    # w_{m,u} は個々の行ではなく、マスク対の全行の重み。
    # 以下は重み候補を得るための式だけ。正しさは check で別検査する。
    cost = [1 if a == b else 2 for a, b in pairs]+[-2]*len(support)+[-256]
    A, rhs = [], []
    for m in support:
        for p in range(1, 16):
            row = [int((a == m and b & p != 0) or (b == m and a & p != 0))
                   for a, b in pairs]
            row.extend(-int(a == m) for a in support)
            free = min(m.bit_count(), p.bit_count())
            row.append(-n[m]*free)
            A.append(row)
            rhs.append(n[m]*(p.bit_count()-free))
    A.append([0]*(len(cost)-1)+[1])
    rhs.append(1)
    result, steps = candidate(A, rhs, cost, limit)
    scale = 1000000
    weights = {(m, u): max(0, floor(val*scale+1e-6))
               for (m, u), val in zip(pairs, result)}
    price = min(scale, max(0, round(scale*result[-1])))
    return weights, scale, price, steps


def check(n, weights, scale, price):
    """非負、対称、各マスクと全ての割当ての不等式を整数で証明する。"""
    assert isinstance(scale, int) and 0 <= price <= scale and scale > 0
    assert isinstance(price, int)
    assert all(isinstance(v, int) and v >= 0 for v in weights.values())
    def W(m, u):
        return weights[min(m, u), max(m, u)]
    penalty = {}
    for m in n:
        # 各三つ組が使う逆側T群は P。空集合も含める。
        def gap(p):
            charge = sum(W(m, u) for u in n if p & u)
            available = min(m.bit_count(), p.bit_count())
            cost = p.bit_count()*scale-(scale-price)*available
            return charge-n[m]*cost
        penalty[m] = max(gap(p) for p in range(16))
        assert penalty[m] >= 0
        assert all(gap(p) <= penalty[m] for p in range(16))
    total = sum(W(m, u) for m in n for u in n)
    extra = total-2*sum(penalty.values())-256*price
    return ceildiv(extra, scale), extra


def closed(n):
    private = min(n[1 << i] for i in range(4))
    denominator = 64*(64-private)
    count = ceildiv(165**2*(64-private)+91**2*private, denominator)
    return private, count


def main():
    parser = ArgumentParser()
    parser.add_argument('witness', nargs='?', default=Path(__file__).resolve().parents[1]/'modes/witness.py')
    parser.add_argument('--steps', type=int, default=350)
    parser.add_argument('--weights', action='store_true')
    args = parser.parse_args()
    sides, n, mixed = read_w4(args.witness)
    print('所有群マスク 1..15 の件数', [n[m] for m in range(1, 16)])
    private, pure = closed(n)
    print('専属数の最小値・閉形式の逆側T下限', private, pure)
    w, scale, price, steps = packed(n, args.steps)
    paid, numerator = check(n, w, scale, price)
    print('重み候補の反復数、価格、分母、検査分子、追加下限',
          steps, price, scale, numerator, paid)
    if args.weights:
        print('重み', w)
    paid = max(paid, pure-256)
    a, b = (mixed_cover(sides, i) for i in (1, 2))
    print('混成自由の1点・2点残し下限', a, b)
    print('先頭512重畳の物理下限、混成固定・混成自由',
          512+mixed+paid, 512+2*(55*a+11*b)+paid)
    assert paid >= ceildiv(165**2, 64)-256


if __name__ == '__main__':
    main()
