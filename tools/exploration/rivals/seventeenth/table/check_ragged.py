"""RAGGED.md の有限検算。Python 3 標準ライブラリのみ。"""

from collections import Counter
from itertools import accumulate, combinations, product
from math import isqrt


def ceildiv(x, y):
    return -(-x // y)


def header(m, b):
    return 4 + 9 * (b + ceildiv(m, b))


def votes(lines):
    """(観測された 1 の数, 線の長さ) の列から E,O,Z。"""
    e = o = z = 0
    for w, g in lines:
        e += min(w, g - w)
        o += int(2*w > g)
        z += int(2*w < g)
    return e, o, z


def price(stat, c):
    e, o, z = stat
    return c*e + min(o, 1+z), e


def brute(word, b, c, outer):
    """基準と全ての二値表を直接列挙。"""
    lines = [t // b if outer else t % b for t in range(len(word))]
    best = None
    for f in product((0, 1), repeat=max(lines)+1):
        e = sum(x != f[i] for x, i in zip(word, lines))
        for p in (0, 1):
            value = (p + sum(x != p for x in f) + c*e, e)
            best = value if best is None else min(best, value)
    return best


def direct(word, b, outer):
    m = len(word)
    n = ceildiv(m, b) if outer else b
    lines = [word[i*b:(i+1)*b] if outer else word[i::b] for i in range(n)]
    return votes((sum(line), len(line)) for line in lines)


def histogram_bounds(pre, lo, hi):
    """幅の区間をその共通部分・和集合で緩和する。"""
    m = len(pre)-1

    def ones(x, y):
        return pre[y]-pre[x] if x < y else 0

    def zeros(x, y):
        return max(0, y-x)-ones(x, y)

    a = ceildiv(m, hi)
    cut = min(lo, m-(a-1)*hi)
    outer = votes((ones(i*hi, min(m, (i+1)*lo)),
                   max(0, min(m, (i+1)*lo)-i*hi)) for i in range(a))

    def band(s, t):
        g = 1+(m-t)//hi
        boxes = []
        for i in range(g):
            x, y = i*hi+s, i*lo+t
            X, Y = i*lo+s, i*hi+t
            low = max(ones(x, y), t-s-zeros(X, Y))
            high = min(t-s-zeros(x, y), ones(X, Y))
            assert 0 <= low <= high <= t-s
            boxes.append((low, high))
        ends = sorted(x for box in boxes for x in box)
        l, u = ends[g-1:g+1]
        e = sum(max(0, left-l, l-right) for left, right in boxes)
        return e, l, t-s-u

    bands = [band(0, cut)]
    if cut != lo:
        bands.append(band(cut, lo))
    inner = tuple(map(sum, zip(*bands)))
    return outer, inner


def all_lags(word, pre):
    """1 回の整数積。短い検算用にシフトで入出力する。"""
    m = len(word)
    x = sum(v << (16*i) for i, v in enumerate(word))
    y = sum(v << (16*i) for i, v in enumerate(reversed(word)))
    z = x*y
    ds = [0]*m
    for d in range(1, m):
        dot = (z >> (16*(m-1+d))) & 65535
        ds[d] = pre[m-d]+pre[m]-pre[d]-2*dot
        assert ds[d] == sum(v != u for v, u in zip(word, word[d:]))
    return ds


def pair_bound(ds, b):
    m = len(ds)
    a = ceildiv(m, b)
    p = m-(a-1)*b
    energy = sum(ds[b::b])
    endpoint = p*(a//2)+(b-p)*((a-1)//2)

    def capacity(e):
        t, r = divmod(e, b)
        return m*t-b*t*t+min(r,p)*(a-1-2*t)+max(0,r-p)*(a-2-2*t)

    start, stop = 0, endpoint
    while start < stop:
        mid = (start+stop)//2
        if capacity(mid) < energy:
            start = mid+1
        else:
            stop = mid
    assert capacity(start) >= energy
    # 任意の非零倍数ラグ。2d>=m のとき全ての組が互いに素。
    lag_min = max((v if 2*d >= m else ceildiv(v,2)
                   for d, v in enumerate(ds) if d and d % b == 0), default=0)
    return max(start, lag_min), energy


def nearest_bounds(m, b, w, floor, c, outer):
    """二候補（外側は短線の採否ごと）と全本数の緩和を照合する。"""
    a = ceildiv(m, b)
    p = m-(a-1)*b
    if outer:
        def test(x, t):
            h = max(floor, abs(b*x+p*t-w))
            return c*h+min(x+t, 1+a-x-t), h
        cand = []
        for t in (0, 1):
            for x in ((w+floor-t*p)//b, ceildiv(w-floor-t*p, b)):
                cand.append(test(min(a-1, max(0, x)), t))
        expected = min(test(x,t) for x in range(a) for t in (0,1))
    elif a == 1:
        return min(w, 1+b-w), 0
    else:
        g = a-1
        def test(y):
            u = g*y+min(y, p)
            l = g*y+max(0, y-b+p)
            h = max(floor, l-w, w-u)
            return c*h+min(y, 1+b-y), h
        x, y = min(m, w+floor), max(0, w-floor)
        high = x//g if x <= g*(b-p) else (x+b-p)//a
        low = ceildiv(y,a) if y <= a*p else ceildiv(y-p,g)
        cand = [test(high), test(low)]
        expected = min(test(t) for t in range(b+1))
    assert min(cand) == expected
    return expected


def sparse_all(word, divisors):
    """稀なビット対を同じ剰余ごとに数える。"""
    m = len(word)
    flip = 2*sum(word) > m
    rare = [v ^ flip for v in word]
    pre = list(accumulate(rare, initial=0))
    positions = [i for i,v in enumerate(rare) if v]
    keys = [Counter() for _ in range(m+1)]
    for i, j in combinations(positions, 2):
        for b in divisors[j-i]:
            keys[b][i%b] += 1
    w = len(positions)
    for b in range(1, m+1):
        a = ceildiv(m, b)
        p = m-(a-1)*b
        singles = w if a == 1 else pre[b]-pre[p] if a == 2 else 0
        pairs = (w-singles if a == 2 else
                 pre[b]-pre[p]+pre[2*b]-pre[b+p] if a == 3 else 0)
        e, o, z = w-singles, singles, b-singles
        for j, n in keys[b].items():
            h = (1+isqrt(1+8*n))//2
            assert h*(h-1) == 2*n
            g = a-int(j >= p)
            e += min(h, g-h)-h
            o += int(2*h > g)
            z -= int(2*h >= g)
            if g == 2:
                pairs -= 2
        assert pairs >= 0
        z -= pairs
        yield (e, z, o) if flip else (e, o, z)


def check_word(word, divisors):
    m = len(word)
    pre = list(accumulate(word, initial=0))
    ds = all_lags(word, pre)
    exact = {}
    for b, sparse in enumerate(sparse_all(word, divisors), 1):
        a, p = ceildiv(m, b), (m-1) % b + 1
        outer, inner = direct(word,b,True), direct(word,b,False)
        exact[b] = outer, inner
        assert inner == sparse
        floor, energy = pair_bound(ds, b)
        assert floor <= inner[0]
        assert energy == sum(sum(line)*(len(line)-sum(line))
                             for line in (word[i::b] for i in range(b)))
        if a == 2:
            singles = pre[b]-pre[p]
            both = (pre[m]-singles-energy)//2
            assert inner == (energy, both+singles, p-both-energy+b-p-singles)
        for axis, stats in ((True,outer),(False,inner)):
            for c in (3,11):
                got = price(stats, c)
                if m <= 7:
                    assert got == brute(word, b, c, axis)
                assert nearest_bounds(m,b,pre[m],0 if axis else floor,c,axis) <= got
    for lo in range(1,m+1):
        for hi in range(lo,m+1):
            ob, ib = histogram_bounds(pre,lo,hi)
            for c in (3,11):
                for b in range(lo,hi+1):
                    assert price(ob,c) <= price(exact[b][0],c)
                    assert price(ib,c) <= price(exact[b][1],c)
                if lo == hi:
                    assert ob == exact[lo][0]


def tiny_fallback():
    """m=257 の一括例と、退避同額を優先する場合。"""
    m = 257
    word = [0]*(m-1)+[1]
    for c in (3,11):
        records = []
        for b in range(2,m):
            sc, e = min(price(direct(word,b,axis),c) for axis in (True,False))
            records.append((header(m,b)+16*sc, 16*e, b))
        assert min(records) == (317,0,16)
        # 同額なら退避を優先する比較規約。
        assert min([(317,0,0)]+records) == (317,0,0)
        assert min([(318,0,0)]+records) == (317,0,16)


if __name__ == "__main__":
    total = 0
    for m in range(1,10):
        divisors = [[] for _ in range(m)]
        for b in range(1,m):
            for d in range(b,m,b):
                divisors[d].append(b)
        for word in product((0,1), repeat=m):
            check_word(word, divisors)
            total += 1
    tiny_fallback()
    print("OK", total, "binary words, both prices, all widths and intervals, 257 rows")
