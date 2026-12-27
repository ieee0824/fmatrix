"""NOTES.md の整数不等式と等号の照合。構成の達成性は別途照合する。"""
from itertools import combinations
from math import comb


def missing(a, q):
    return q * (a - 1) - comb(q, 2)


def cases(a):
    for q in range(a + 1):
        for h in range(a - q + 1):
            yield q, h


def check():
    assert 8400 + 1302 + 128 + 2147 == 11977
    assert 441 * 2 + 21 * 22 + 21 * 22 + 10 * 22 + 11 * 21 == 2257
    assert 1302 - 110 + 2257 == 3449
    assert 2646 - 231 - 128 > 2147
    for a in (21, 22):
        assert max(missing(a, q) - 10*q for q in range(a + 1)) <= 66
        assert max(missing(a, q) - 10*q + h*(a-q-h)
                   for q, h in cases(a)) == a*a//4
    assert max(missing(21, q) - 10*q + h*(20-q-h)
               for q, h in cases(21)) == 100
    assert 2247 - 66 - 22 > 2147

    # k=2、H が道2本の場合。各道上での向きを選んで全配置を列挙。
    # 低次数点が存在しないときの非道は、全点を高次数とする下界で十分。
    for a in (21, 22):
        assert 2247 + 11*a - comb(a, 2) > 2147
    eq = set()
    for a in (21, 22):
        for large in combinations(range(5), 23 - a):
            sizes = tuple(21 + int(i in large) for i in range(5))
            for cut in (1, 2):
                paths = (sizes[:cut], sizes[cut:])
                fixed = sum(u*v for p in paths for u, v in zip(p, p[1:]))
                b = int(paths[0] == (22,))
                # 非自明な道で22列の端を一つだけ課金。二つ目の課金は
                # 片方の道の向きだけでは決まらないので等号時に別途確認。
                pay = int(any(len(p) > 1 and 22 in (p[0], p[-1]) for p in paths))
                for q, h in cases(a):
                    bound = (fixed + a*(42+b) + 11*q + pay*h
                             - missing(a, q) - h*(a-q-h))
                    assert bound >= 2147
                    if bound != 2147:
                        continue
                    assert (a, q, h) == (21, 0, 10)
                    if b == 0:
                        # 等号には全群間ペアが欠け、他の22列の端にも
                        # 10点以上接するためここでは等号にならない。
                        endpoints = sum((p[0] == 22) + (p[-1] == 22)
                                        for p in paths if len(p) > 1)
                        assert endpoints == 2
                        continue
                    eq.add((a, paths[0], min(paths[1], paths[1][::-1]), h))
    assert eq == {(21, (22,), (21, 21, 21, 22), 10)}
    print("整数下界 11977、等号の配置", eq)


if __name__ == "__main__":
    check()
