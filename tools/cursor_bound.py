"""ShareGuarded の2配置を、指定された旧・新のバイト式で独立検算。"""

from fractions import Fraction
from itertools import combinations, combinations_with_replacement, islice
from typing import NamedTuple


class Layout(NamedTuple):
    fixed: int
    header: int
    ref: int
    long: int


OLD = Layout(252, 8, 13, 0)
MERGE = Layout(236, 8, 5, 0)
REG = Layout(232, 4, 5, 8)


def count(u):
    blocks, tail = divmod(u, 4094)
    return (blocks + (tail > 0), 16*blocks + (tail+255)//256, blocks + (tail >= 256))


def direct(layout, u):
    headers, chunks, long = count(u)
    return 4*headers + chunks + layout.long*long


def charge(layout, n, removed, refs):
    return layout.ref*((refs+2046)//2047) + direct(layout, n-removed) - direct(layout, n)


def saving(f, t):
    return 6*f*t - (6*t + 10 + 10*f)


def check_local():
    for u in range(65537):
        h, j, long = count(u)
        assert u < 256 or u >= 256*h
        assert 8*long - 4*h <= (4 if u <= 4094 else 64)
        if u:
            assert all(x >= y for x, y in zip((h, j, long), count(u-1)))
        if u >= 256:
            assert j >= count(u-256)[1] + 1
        if u >= 4094:
            assert (h, j, long) == tuple(x+y for x, y in zip(count(u-4094), (1, 16, 1)))
    for r in range(1, 32769):
        assert 2*(r-1) >= 4094*((r+2046)//2047 - 1)

    for t in range(2, 257):
        for layout in (MERGE, REG):
            assert charge(layout, 257+t, t, 1) == 5-(t == 256)
            assert charge(layout, t, t, 1) == -layout.long*(t == 256)
        for n, limit in ((257+t, 9), (15*4094+257+t, 69)):
            extra = 5 - 4*count(n)[0] + direct(REG, n-t) - direct(OLD, n)
            assert extra == limit-(t == 256)
        for f in range(2, 513):
            b = saving(f, t)
            if f+t+5 > f*t or b < 0:
                continue
            assert (f, t) == (11, 2) or 1000*b >= 1000 + max(0, f-11)
            assert (b >= f*(5-(t == 256))+16) == ((6*t-15+(t == 256))*f >= 6*t+26)


def check_anchor():
    # 可否判定で同一の行の節約を2回加えた場合の反例。
    lengths = [256]*8 + [5]*3
    assert saving(11, 2) == 0
    assert 16 + 2*sum(charge(REG, n, 2, 1) for n in lengths) == -2
    assert 16 + sum(charge(REG, n, 4, 2) for n in lengths) == 7
    # 見出しと分割の両側で、位置数・参照数と負担を割り当てる参照を動かす。
    checks = 0
    for cfg in (MERGE, REG):
        for n in (5, 256, 257, 512, 4094, 4095, 4096, 4350, 8190, 65536):
            for r in range(1, 5):
                for ts in combinations_with_replacement((2, 3, 8, 254, 255, 256), r):
                    if sum(ts) > n:
                        continue
                    p = [charge(cfg, n, t, 1) for t in ts]
                    actual = charge(cfg, n, sum(ts), r)
                    assert actual <= min(p)
                    for anchor in range(-1, r):
                        assert actual <= sum(x if i == anchor else max(0, x) for i, x in enumerate(p))
                        checks += 1
    print("anchor checks", checks)


def check_auto():
    def choose_reg(h, u, long):
        return 7*long <= 1+h+2*u

    for h in range(1, 97):
        for u in range(h+1):
            for long in range(u+1):
                if choose_reg(h, u, long):
                    assert 8*long < 4+4*h
                else:
                    assert 5*long > 1+h
                    assert 20+9*h <= 47*long and 5*h < 25*long
    assert 1 + Fraction(47, 1536) < Fraction(23113800, 19509359)
    assert 1 + Fraction(25, 1536) < Fraction(23113800, 22392919)
    assert choose_reg(720885, 720885, 0)


def bound(new, base, expected):
    # 255係数それぞれの24列で257組の異なる位置対を作れる。
    assert len(set(islice(combinations(range(24), 2), 257))) == 257
    d, m = 255*257, 11*257
    g = 11*d
    assert d == 65535 and g == 255*m
    # 各行 n=3, u=1, r=1。全クラスで配列の費用は直接と共有が同額。
    q = new.fixed + 16 + 16*m + (new.header + 18 + new.ref + direct(new, 1))*g
    q0 = base.fixed + 16*m + (base.header + 18 + direct(base, 3))*g
    assert (q, q0) == expected
    a = 5 + new.header - base.header
    c = new.fixed - base.fixed + 16
    p = Fraction(q-q0, q0)
    e = a - p*(base.header + 23 + Fraction(16, 255))
    assert (p > Fraction(4, 25) if a == 5 else p > Fraction(1, 32))
    assert 0 < e < Fraction(1, 1000) and p*base.fixed == c + 11*e*d
    assert 16*p*Fraction(244, 255) > 11*e
    assert p*(base.header+29) > a + Fraction(1, 10)
    assert p*1536 > 9 + Fraction(1, 10)
    for n in range(4):
        b = base.header + 6*n + direct(base, n) + Fraction(16, 255)
        for t in [0, *range(2, n+1)]:
            r = int(t > 0)
            penalty = new.header - base.header + 5*r + direct(new, n-t) - direct(base, n)
            slack = p*b + e*r - penalty
            assert slack == 0 if (n, t) == (3, 2) else slack > Fraction(1, 10)
    print(f"{new.fixed}/{base.fixed}  Q/Q0 <= {q}/{q0} = {q/q0:.9f}")


if __name__ == "__main__":
    if not __debug__:
        raise SystemExit("assert を有効にして実行してください")
    check_local()
    check_anchor()
    check_auto()
    bound(MERGE, MERGE, (25997344, 22392903))
    bound(REG, REG, (23113800, 19509359))
    bound(MERGE, OLD, (25997344, 22392919))
    bound(REG, OLD, (23113800, 22392919))
