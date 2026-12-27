"""11色各2点、色番号の同時巡回で不変な9+9ビット案の有限検査。
異色型が両窓とも4軌道以下でも、同色対型を両側に全て許して必要条件を検査。
5+5 は2点ずつ3色の15軌道を覆える数が3×3+5=14以下なので除外する。
"""
from itertools import combinations


def orbit(t):
    return min(tuple(sorted((x-i) % 11 for x in t)) for i in t)


def split(s):
    """全10通りの無向分割。重複色は区別してからまとめる。"""
    for i, j in combinations(range(1, 6), 2):
        yield (s[0], s[i], s[j]), tuple(s[t] for t in range(1, 6) if t not in (i, j))


def label(t):
    a, b, c = sorted(t)
    if a == b:
        return 15+(c-a) % 11-1
    if b == c:
        return 15+(a-b) % 11-1
    return ranks[orbit(t)]


def requirements(rows):
    return sorted({tuple(sorted({tuple(sorted((label(a), label(b))))
                                for a, b in split(s)})) for s in rows}, key=len)


def constraints():
    same1 = [(0, 0)+s for s in combinations(range(1, 11), 4)]
    same2 = [(0, 0, i, i, j, k) for i in range(1, 11)
             for j, k in combinations([x for x in range(1, 11) if x != i], 2)]
    same3 = [(0, 0, i, i, j, j) for i, j in combinations(range(1, 11), 2)]
    return requirements(same1), requirements(same2+same3)


def feasible(left, right, req):
    return all(any(((left >> i) & (right >> j) | (right >> i) & (left >> j)) & 1
                   for i, j in row) for row in req)


def test(a_count, b_count, a_aux, b_aux):
    req0 = requirements({orbit(s) for s in combinations(range(11), 6)})
    req1, req23 = constraints()
    cover = [[0]*15 for _ in range(15)]
    for t, row in enumerate(req0):
        for i, j in row:
            cover[i][j] |= 1 << t
            cover[j][i] |= 1 << t
    full = (1 << len(req0))-1
    both = sum(1 << i for i in range(15, 25))
    rights = [(s, sum(1 << i for i in s)) for s in combinations(range(15), b_count)]
    aux = lambda t: [sum(1 << i for i in s) for s in combinations(range(15, 25), t)]
    left_aux, right_aux = aux(a_aux), aux(b_aux)
    stats = [0]*4
    for ss in combinations(range(15), a_count):
        # 同時に色を単元倍する対称性で左側候補を減らす。
        if any(tuple(sorted(ranks[orbit(tuple(i*m % 11 for i in triples[t]))]
                            for t in ss)) < ss for m in range(2, 11)):
            continue
        add = [0]*15
        for a in ss:
            for i in range(15):
                add[i] |= cover[a][i]
        left = sum(1 << i for i in ss)
        for rr, right in rights:
            test0 = add[rr[0]] | add[rr[1]] | add[rr[2]]
            if b_count == 4:
                test0 |= add[rr[3]]
            if test0 != full:
                continue
            stats[0] += 1
            if not feasible(left | both, right | both, req1):
                continue
            stats[1] += 1
            if not feasible(left | both, right | both, req23):
                continue
            stats[2] += 1
            # まず片側に必要な重複型を絞り込む。
            al = [x for x in left_aux if feasible(left | x, right | both, req1)]
            ar = [y for y in right_aux if feasible(left | both, right | y, req1)]
            for x in al:
                for y in ar:
                    if not feasible(left | x, right | y, req1):
                        continue
                    if not feasible(left | x, right | y, req23):
                        continue
                    stats[3] += 1
                    print('候補', [triples[t] for t in ss],
                          [triples[t] for t in rr],
                          [i-14 for i in range(15,25) if (x >> i) & 1],
                          [i-14 for i in range(15,25) if (y >> i) & 1])
                    print('打ち切り時の件数', stats)
                    return True
    print('異色と同色の軌道数', a_count, b_count, a_aux, b_aux,
          '色制約', len(req0), len(req1), len(req23), '通過', stats)
    return False


def main():
    # 4+4 は同色を全て許した緩和。候補が出た場合だけ細分が別途必要。
    assert not test(4, 4, 10, 10)
    test(5, 4, 3, 7)
    test(5, 3, 3, 10)


triples = sorted({orbit(t) for t in combinations(range(11), 3)})
ranks = {t: i for i, t in enumerate(triples)}
if __name__ == '__main__':
    main()
