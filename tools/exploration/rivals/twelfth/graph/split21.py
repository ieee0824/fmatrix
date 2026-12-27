"""21点の全6集合を1群256対256が受け持つ場合の、整数分割の必要条件。

点の次数で二分した後、4＋2と5＋1だけで矛盾するかを調べる。
残る場合は最初の個数を表示する。その個数は構成と限らない。
"""
from math import comb
from fractions import Fraction


def ceildiv(x, y):
    return -(-x//y)


def required(n):
    if n < 6:
        return 0
    z = 1
    for i in range(7, n+1):
        z = ceildiv(i*z, i-3)
    return z


def score_bound():
    v = comb(21, 3)
    base = Fraction(800*256**2, v)+16*256
    add = Fraction(30, 171)
    total = Fraction(1536**2, 21)
    den = 4*add
    limit = (base+add*total-comb(21, 6))//den
    assert limit == 12771 and limit//36 == 354
    assert 2*35*(256-35) < comb(20, 5)
    print('積の総和、少数点次数の総和の上限', limit, limit//36)


def test(n, cap=354):
    m = 21-n
    # X は n 点。A の Y 点数別の個数を (a0,u,a,c) と書く。
    # B の X 点数別の個数は (b0,v,b,d)。少数点次数は u+v+2(a+b)+3(c+d)。
    ca = max(0, 256-comb(n, 3))
    cb = max(0, 256-comb(m, 3))
    lo_c = required(m)
    lo_d = required(n)
    # a0<=C(n,3), b0<=C(m,3) から R>=ca+cb+a+b+2(c+d)。
    budget = cap-ca-cb
    tested = [0, 0, 0, 0]
    if budget < 2*(lo_c+lo_d):
        return None, tested
    # n<=5 のとき A のうち Y が2点以上の三つ組にも下限がある。
    more = max(0, ca-m*comb(n, 2))
    if cap < ca+cb+max(more, lo_c)+lo_c+2*lo_d:
        return None, tested
    assert 6 <= n <= 10
    x4, x5 = comb(n, 4)*comb(m, 2), comb(n, 5)*m
    y4, y5 = comb(m, 4)*comb(n, 2), comb(m, 5)*n
    x1, x2 = comb(n-1, 3), comb(n-2, 3)
    y1, y2 = comb(m-1, 3), comb(m-2, 3)
    for c in range(lo_c, min(comb(m, 3), budget//2-lo_d)+1):
        for d in range(lo_d, min(comb(n, 3), budget//2-c)+1):
            tested[0] += 1
            spare = budget-2*(c+d)
            # v <= cap-ca-2c-3d-a-2b, y5 <= y2*a+c*v
            v0 = cap-ca-2*c-3*d
            if v0 < 0:
                continue
            if y2 <= c:
                start = 0
                if y5 > c*v0:
                    continue
            else:
                start = max(0, ceildiv(y5-c*v0, y2-c))
            for a in range(start, spare+1):
                tested[1] += 1
                u_lo = max(0, ca-a-c)
                v_lo = max(0, ceildiv(y5-y2*a, c))
                uv0 = cap-2*a-3*(c+d)
                # x5 <= x2*b+d*u, u <= uv0-v_lo-2b
                coeff = x2-2*d
                need = x5-d*(uv0-v_lo)
                first = 0
                last = min(spare-a, (uv0-u_lo-v_lo)//2)
                if coeff > 0:
                    first = max(0, ceildiv(need, coeff))
                elif coeff < 0:
                    last = min(last, need//coeff)
                elif need > 0:
                    continue
                for b in range(first, last+1):
                    tested[2] += 1
                    uv = uv0-2*b
                    low = max(u_lo, ceildiv(x5-x2*b, d))
                    high = uv-max(v_lo, cb-b-d)
                    if low > high:
                        continue
                    # u+v<=uv を緩和し、v=uv-u として両4＋2条件を強める。
                    # x4 <= x1*v+b*u+a*d, y4 <= y1*u+a*v+b*c
                    for slope, rhs in ((b-x1, x4-x1*uv-a*d),
                                       (y1-a, y4-a*uv-b*c)):
                        if slope > 0:
                            low = max(low, ceildiv(rhs, slope))
                        elif slope < 0:
                            high = min(high, rhs//slope)
                        elif rhs > 0:
                            high = low-1
                    if low <= high:
                        tested[3] += 1
                        return (low, uv-low, a, b, c, d), tested
    return None, tested


if __name__ == '__main__':
    score_bound()
    for n in range(11):
        first, tested = test(n)
        print(n, tested, first)
