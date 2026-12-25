"""旧 ARMv6 Share4 のデータ読み書き量を整数で検算する。"""

from fractions import Fraction
from itertools import combinations, islice


def headers(n):
    return (n + 4093)//4094


def chunks(n):
    return 16*(n//4094) + (n % 4094 + 255)//256


def overhead(n, direct, refs):
    return (13*((refs+2046)//2047) - 4*(headers(n)-headers(direct))
            - chunks(n) + chunks(direct))


def array_saving(f, t):
    return 6*f*t - 6*t - 10 - 10*f


def io(f, n, supports):
    """同じ長さの f 行。全員が supports の全ての和を参照する。"""
    d, terms = len(supports), sum(supports)
    u, h = n-terms, max(1, headers(n))
    assert u >= 0 and all(2 <= t <= 256 for t in supports)
    # 呼出し、Go ラッパー、アセンブリの順。メモリ命令に沿って数える。
    read, write = 4*(11+18+7), 4*(11+13+3)
    if d:
        read += 4*4
    for t in supports:
        read += 2 + (2+4)*t
        write += 8
    for _ in range(f):
        raw, ref = u, d
        for _ in range(h):
            read += 4+4
            if ref:
                r = min(ref, 2047)
                read += 4+4+1 + (2+8)*r
                write += 4
                ref -= r
            if raw:
                length = min(raw, 4094)
                raw -= length
                read += 4
                while length:
                    take = min(length, 256)
                    read += (2+4)*take + 1
                    length -= take
        assert not (raw or ref)
        write += 4*4
    a = 5*d + 3*(terms + f*u) + 5*f*d
    expected = (252 + 16*f + 8*f*h + 2*a + 13*f*((d+2046)//2047)
                + 4*f*headers(u) + f*chunks(u) + 16*(d > 0))
    assert read+write == expected
    return expected


def check_examples():
    for f, n, ts, want in (
        (11, 2, [2], -104), (2, 11, [11], 4), (2, 12, [11], -6),
        (2, 16, [8, 8], 4), (11, 4094, [2]*2047, 61),
        (11, 4096, [2]*2048, None), (2, 4095, [256], None),
        (2, 65536, [256]*256, None),
    ):
        delta = io(f, n, []) - io(f, n, ts)
        b = sum(array_saving(f, t) for t in ts)
        assert delta == b - f*overhead(n, n-sum(ts), len(ts)) - 16
        assert delta >= b - f*sum(overhead(n, n-t, 1) for t in ts) - 16
        assert want is None or want == delta


def check_proof():
    # 端数のない最大の構成。大きい行列本体は生成しない。
    pairs = list(islice(combinations(range(24), 2), 257))
    assert len(set(pairs)) == 257
    k = 24*255 + 256 + 256
    m, d = 11*len(pairs), 255*len(pairs)
    g = 255*m
    assert m*k < 2**27 and k <= 65536 and d == 65535 and g == 11*d
    q0 = 252 + 16*m + 31*g
    q = q0 + 13*g + 16
    assert (q, q0) == (31764440, 22392919)
    p = Fraction(q-q0, q0)
    e = 13 - p*(31+Fraction(16, 255))
    assert Fraction(2, 5) < p and 0 < e < Fraction(1, 1000)
    assert 252*p == 16 + 11*d*e
    assert 16*p*(1-Fraction(11, 255)) > 11*e

    for n in range(65537):
        h = max(1, headers(n))
        u = max(0, n-256)
        assert 0 <= headers(n)-headers(u) <= 1
        assert int(n >= 256) <= chunks(n)-chunks(u) <= 2
        assert n == 0 or chunks(n) >= chunks(n-1)
        if n >= 4:
            assert n >= 4*h and 2*(12*h + 6*n + chunks(n)) >= 5*(13*h + 1)
        else:
            cost = 8*h + 6*n + 4*headers(n) + chunks(n) + Fraction(16, 255)
            for t in [0, *range(2, n+1)]:
                r = int(t > 0)
                slack = p*cost + e*r - overhead(n, n-t, r)
                assert slack == 0 if (n, t) == (3, 2) else slack >= 1
    for r in range(2, 32769):
        assert 13*((r+2046)//2047) <= 7*r

    for t in range(2, 257):
        for f in range(2, 513):
            b = array_saving(f, t)
            safe = (6*t - 23 + (t == 256))*f >= 6*t + 26
            assert safe == (b >= f*overhead(t+1, 1, 1) + 16)
            if f+t+5 <= f*t and b >= 0:
                assert (f, t) == (11, 2) or 1000*b >= 1000 + max(0, f-11)
    print(f"Q/Q0 <= {q}/{q0} = {q/q0:.9f}, m={m}, k={k}, D={d}, groups={g}")


if __name__ == "__main__":
    if not __debug__:
        raise SystemExit("assert を有効にして実行してください")
    check_examples()
    check_proof()
