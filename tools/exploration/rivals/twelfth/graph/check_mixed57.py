"""TWO_GROUPS.md 第5節の定数だけを確認する。外部依存なし。"""
from math import comb


def ceildiv(x, y):
    return -(-x//y)


def main():
    assert min(comb(a, 2)+comb(11-a, 2) for a in range(12)) == 25
    assert ceildiv(10*(10-4), 8) == 8
    for z in range(12):
        k = 11-z
        minimum = max(0, ceildiv(k*(k-3), 6))
        assert minimum >= 13-2*z
        for w in range(minimum, 111):
            assert z*min(w, max(0, 16-w)) >= 18-w-6*(w+2*z-13)
    m = 56
    low = 740-6*m
    assert low == 404
    gaps = []
    for t in range(low, 487):
        need32 = 32*152*(t-334)
        unusable = 10560-82*m-12*t
        upper32 = 16*m*t+(t-low)**2-32*unusable
        gaps.append(need32-upper32)
        assert need32 > upper32
    assert min(gaps) == 448*32
    print('11＋11の任意分割、異なる混成の必要数、最小矛盾幅', m+1, min(gaps)//32)


if __name__ == '__main__':
    main()
