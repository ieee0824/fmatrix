"""ShareGuarded の独立全探索と、幅・利用者数による有理数の上界。"""

from collections import Counter
from fractions import Fraction
from functools import cache
from itertools import combinations, combinations_with_replacement


# 各直線は (h + s*z)/x の分子2項と分母。axis=0 は容量、1 は読み書き。
RECTANGLES = ((11, 2), (4, 3), (3, 4), (2, 7))


def allowed(f, t):
    return any(f >= u and t >= v for u, v in RECTANGLES)


def lines(axis, width, users=None):
    """上下に共通の直線と、共有を直接に戻したときの上側専用の直線。"""
    base = {(13, 1, (1, 3)[axis])}
    for lo, start in RECTANGLES:
        if width < start or (users is not None and users < lo):
            continue
        for f in lo, users:
            for t in start, width:
                if f is None:  # f → ∞。分子、分母とも f で割る。
                    base.add((17, t, (1, 5)[axis]))
                else:
                    base.add((17*f + 13*t + 45, f*t, (f + t + 5, 5*f + 3*t + 5)[axis]))
    high = base.copy()
    if axis == 0 and width >= 2 and (users is None or users >= 8):
        f = 10 if users is None else min(users, 10)
        high.add((26*f, 2*f, f + 7))
    if axis == 1 and width >= 6 and (users is None or users >= 2):
        high.add((156, 12, 33))
    return base, high


def certificate(axis, width, users=None):
    """H+s*z で上下を挟む証明の最良比。None の s は z だけを使う極限。"""
    low, high = lines(axis, width, users)
    slopes = {Fraction(0)}
    for (a, b, d), (p, q, r) in combinations(high, 2):
        if b*r != q*d:
            slopes.add(Fraction(p*d - a*r, b*r - q*d))
    # 全直線の傾きが正。正の無限遠は z のみで比較できる。
    best = max(Fraction(b, d) for _, b, d in high) / min(Fraction(b, d) for _, b, d in low)
    witness = None
    for s in sorted(slopes):
        # 共通の s の分母は最後の除算で消える。
        vals = {(h, z, x): Fraction(h*s.denominator + z*s.numerator, x) for h, z, x in high}
        bottom = min(vals[key] for key in low)
        if bottom > 0 and (ratio := max(vals.values()) / bottom) <= best:
            best, witness = ratio, s
    return best, witness


def verify_finite(axis, width, users, ratio, s):
    """有限の上限では角点の外も含め、全ての f,t を直接検算する。"""
    x, y = s.denominator, s.numerator
    low, high = lines(axis, width, users)
    d = min(Fraction(x*h + y*z, v) for h, z, v in low)
    r = max(Fraction(x*h + y*z, v) for h, z, v in high)
    assert d > 0 and r/d == ratio
    for f in range(1, users+1):
        for t in range(1, width+1):
            z = f*t
            c, a = f+t+5, 5*f+3*t+5
            direct = (z, 3*z)[axis]
            shared = (c, a)[axis]
            ok = c <= z and a <= 3*z
            numerator = x*(7*c+2*a if ok else 13*z) + y*z
            assert d.numerator*(shared if ok else direct) <= numerator*d.denominator
            assert numerator*r.denominator <= r.numerator*min(direct, shared)


def check_bounds():
    # 7〜256の各幅で、証明式の上下限を角点に直接代入する。
    for w in range(7, 257):
        for axis, x, y, d, r in (
            (0, 7*(w - 1), -34, 85*w - 119, 119*w - 187),
            (1, 5*(18*w - 35), 595, 306*w - 357, 425*w - 595) if w <= 35 else
            (1, 5*(11*w - 20), 365, 187*w - 194, 260*w - 340),
        ):
            low, high = lines(axis, w)
            assert min(x*h + y*z - d*v for h, z, v in low) == 0
            assert max(x*h + y*z - r*v for h, z, v in high) == 0
            if w in (7, 8, 34, 35, 36, 64, 256):
                assert certificate(axis, w) == (Fraction(r, d), Fraction(y, x))

    changed = set()
    for f in range(1, 513):
        for t in range(1, 257):
            z = f*t
            c, a = f + t + 5, 5*f + 3*t + 5
            old = 7*c + 2*a < 13*z
            keep = old and c <= z and a <= 3*z
            assert keep == allowed(f, t)
            if keep != old:
                changed.add((f, t))
            h = 7*c + 2*a if keep else 13*z
            assert 241*h <= 260*min(13*z, 7*c + 2*a)
            assert (h == 13*z and c < z) == (t == 2 and 8 <= f <= 10)
            assert (h == 13*z and a < 3*z) == (f == 2 and t == 6)
    assert changed == {(8, 2), (9, 2), (10, 2)}

    for users in (11, 16, 32, 96, 256, 512, 4352, None):
        rc, sc = certificate(0, 256, users)
        ra, sa = certificate(1, 256, users)
        if users is not None and users <= 256:
            verify_finite(0, 256, users, rc, sc)
            verify_finite(1, 256, users, ra, sa)
        print(f"L=256 F={users or 'inf'} C={rc} sC={sc} A={ra} sA={sa}")


@cache
def partitions(k):
    """同額時の優先順で全ての列区切りを並べる。"""
    result = []
    for mask in range(1 << (k - 1)):
        ends = [0] + [j for j in range(1, k) if mask & (1 << (j - 1))] + [k]
        widths = tuple(j-i for i, j in zip(ends, ends[1:]))
        result.append(widths)
    return sorted(result, key=lambda w: (len(w), tuple(-x for x in reversed(w))))


def exhaustive(rows, copies, widths, z):
    """全クラスの選択を列挙。費用は直接と共有の定義から数える。"""
    # 元の2費用、不許可の共有だけ除いた2費用、元の全クラスの可否。
    plans = [(z, 3*z, z, 3*z, True)]
    start = 0
    for length in widths:
        mask = ((1 << length) - 1) << start
        start += length
        for support, n in Counter(row & mask for row in rows).items():
            f, t = n*copies, support.bit_count()
            if f < 2 or t < 2:
                continue
            dc, da = f + t + 5 - f*t, 5*f + 3*t + 5 - 3*f*t
            ok = dc <= 0 and da <= 0
            plans += [(c+dc, a+da, u+dc*ok, v+da*ok, legal and ok)
                      for c, a, u, v, legal in plans]

    c, a, u, v, _ = min(plans, key=lambda p: 7*p[0]+2*p[1])
    # 別の共有で損失を相殺できても、不許可のクラスを含む計画は除く。
    gc, ga, *_ = min((p for p in plans if p[4]), key=lambda p: 7*p[0]+2*p[1])
    assert (gc, ga) == (u, v)
    return (len(plans), min(p[0] for p in plans), min(p[1] for p in plans),
            (7*c+2*a, widths, c, a), (7*u+2*v, widths, u, v))


def segment_costs(rows, copies, k):
    """別経路の検算。各区間で位置列を作り直して長方形の条件を適用。"""
    table = {}
    for i in range(k):
        for j in range(i+1, k+1):
            supports = Counter(tuple(x for x in range(i, j) if row & (1 << x)) for row in rows)
            c = a = 0
            for support, count in supports.items():
                t, f = len(support), count*copies
                if allowed(f, t):
                    c += f + t + 5
                    a += 5*f + 3*t + 5
                else:
                    c += f*t
                    a += 3*f*t
            table[i, j] = c, a
    return table


def dynamic(table, k, limit):
    best = [(0, (), 0, 0)]
    for j in range(1, k+1):
        choices = []
        for i in range(max(0, j-limit), j):
            _, widths, c, a = best[i]
            dc, da = table[i, j]
            c, a = c+dc, a+da
            choices.append((7*c+2*a, widths+(j-i,), c, a))
        # i の昇順が末尾の幅の降順。同額・同区画数なら最初を取る。
        best.append(min(choices, key=lambda p: (p[0], len(p[1]))))
    return best[k]


def inspect(rows, copies, k, stats):
    z = copies*sum(row.bit_count() for row in rows)
    cuts = [exhaustive(rows, copies, w, z) for w in partitions(k)]
    costs = segment_costs(rows, copies, k)
    stats["inputs"] += 1
    stats["plans"] += sum(p[0] for p in cuts)
    for limit in range(1, k+1):
        feasible = [p for p in cuts if max(p[3][1]) <= limit]
        _, _, _, old, post = min(feasible, key=lambda p: p[3][0])
        guard = min(feasible, key=lambda p: p[4][0])[4]
        assert guard == dynamic(costs, k, limit)
        cmin = min(p[1] for p in feasible)
        amin = min(p[2] for p in feasible)
        h, w, c, a = guard
        assert c <= z and a <= 3*z and old[0] <= h <= post[0]
        assert 5*c <= 7*cmin and 187*a <= 260*amin and 241*h <= 260*old[0]
        stats["limits"] += 1
        stats["new_cut"] += w != old[1]
        stats["gain"] += h < post[0]
        stats["gap"] += post[0] - h
        yield old, post, guard


def check_cuts():
    for k, size, copies in ((3, 10, 1), (4, 4, 2), (4, 4, 3), (4, 4, 5)):
        stats = Counter()
        for rows in combinations_with_replacement(range(1, 1 << k), size):
            list(inspect(rows, copies, k, stats))
        print(f"k={k} rows={size} copies={copies}", dict(stats))

    # 111 が4行、先頭2列を使う 110 が6行。第0列は最下位ビット。
    result = list(inspect((7,)*4 + (3,)*6, 1, 3, Counter()))
    assert result[2] == ((293, (2, 1), 21, 73), (312, (2, 1), 24, 72), (308, (3,), 24, 70))
    result = list(inspect((3,), 10, 2, Counter()))
    assert result[1][0][0] == 241 and result[1][2][0] == 260
    result = list(inspect((63,), 10, 6, Counter()))
    assert result[3] == ((508, (2, 4), 36, 128), (527, (2, 4), 39, 127), (508, (3, 3), 36, 128))
    # 合計だけを見ると、別のクラスの節約で相殺できる。
    result = list(inspect((3,)*10 + (28,)*4, 1, 5, Counter()))
    assert result[4] == ((393, (5,), 29, 95), (412, (5,), 32, 94), (412, (5,), 32, 94))


if __name__ == "__main__":
    if not __debug__:
        raise SystemExit("assert を有効にして実行してください")
    check_bounds()
    check_cuts()
