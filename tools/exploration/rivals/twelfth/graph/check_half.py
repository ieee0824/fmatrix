"""HALF.md の整数検査。外部依存、候補族の探索、構成側コードの呼出しはない。"""
from itertools import combinations_with_replacement
from math import comb


def ceildiv(x, y):
    return -(-x//y)


def pair_hit(n):
    """5点集合を全て打つ点対数の下限。"""
    return ceildiv(n*n-4*n, 8)


def quad_hit():
    # f(7), f(10) は、全再帰下限のほかに次数列と削除後の次数を使う。
    f = {4: 1}
    for n in range(5, 12):
        f[n] = ceildiv(n*f[n-1], n-3)
        if n == 7:
            assert f[n] == 11 and f[n-1]-f[n-2] == 3
            # 次数上限5からの不足は2。可能な列は3が1つ、または4が2つ。
            assert n*5-3*f[n] == 2
            assert 3-3 == 0 and 2*4-5*(4-3) == 3
            # 次数4の点を一つ除くと、他方を含む三つ組は1個しかない。
            assert 4-3 == 1 and 3+6 < comb(5, 3)
            f[n] += 1
        if n == 10:
            assert f[n] == 43 and f[n-1]-f[n-2] == 10
            assert n*13-3*f[n] == 1
            assert 9*(12-10) < 2*12
            f[n] += 1
    assert list(f.values()) == [1, 3, 6, 12, 20, 30, 44, 61]
    return f


def force(total, active, f):
    # Sが4点のうち非活性点を全て取る。必要件数を非活性点数で分ける。
    lower = (f[active], comb(active, 2)-active**2//4, active-1, 1)
    return sum(comb(total-active, j)*c for j, c in enumerate(lower))


def bit_shapes():
    possible = []
    for g in range(18):
        for ell in range(18-g):
            r = 17-g-ell
            G, s, t = 1 << g, 1 << ell, 1 << r
            if G*s < 165 or G*t < 1045 or G*(s+t) >= 2560:
                continue
            possible.append((g, ell, r))
            for left in range(G+1):
                right = G-left
                assert (min(left, right)*t < 550 or max(left, right)*s < 165)
    assert possible == [(2, 6, 9)]
    print('片側条件を使う前に2,560件未満で残る (g,ℓ,r)', possible)


def splits():
    rows = []
    for n in range(7, 12):
        m = 22-n
        U = (n-3)*comb(m, 2)+(m-3)*comb(n, 2)
        W = m*pair_hit(n)+n*pair_hit(m)
        P = ceildiv(comb(n, 3)*comb(m, 3)+comb(n, 6)+comb(m, 6), 128)
        rows.append((U, W, P, U+P, U+W+P))
    assert rows == [(672, 192, 164, 836, 1028),
                    (763, 200, 183, 946, 1146),
                    (828, 213, 202, 1030, 1243),
                    (867, 216, 216, 1083, 1299),
                    (880, 220, 220, 1100, 1320)]
    print('7+15～11+11の混成・追加・純粋・混在可・同側群', rows)


def concentration():
    # 9枠が相異なる活性点に対応するとき、h の値が2点以上で重なる色を選ぶ。
    # k_i=h_i になる点があるため、他の色の点が2つ以上あると失敗する。
    count = 0
    for h in combinations_with_replacement(range(4), 9):
        sizes = [h.count(c) for c in range(4)]
        if any(2 <= d < 8 for d in sizes):
            continue
        assert max(sizes) >= 8
        count += 1
    assert count == 4+4*3


if __name__ == '__main__':
    bit_shapes()
    f = quad_hit()
    values = [force(11, i, f) for i in range(8, 12)]
    assert values == [78, 70, 64, 61]
    assert [force(10, i, f) for i in (7, 8)] == [58, 51]
    print('活性点8～11の必要件数', values)
    concentration()
    splits()
