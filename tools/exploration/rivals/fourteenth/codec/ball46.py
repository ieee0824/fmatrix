"""46列、16点、5交換以内。ball.py と同じディレクトリで python3 -B ball46.py。"""
from itertools import combinations
from random import Random

from ball import bits, carry_d, masks, minus, plus, rank, signed16, small_masks, value

MASK = (1 << 30) - 1
P = (1 << 16) - 1
PIV = 15
FIXED = (1 << 12) | (1 << 13)


def wide(i):
    return i % 15 in (0, 1, 5)


def hole(i, j):
    """同じ側の局所番号 i<j を受け取る。"""
    return i in (0, 1) and j in (2, 3)


def allow(i, j, k):
    """対 i,j を、逆側の単独 k とともに残せるか。全て0..14の局所番号。"""
    if not wide(k):
        return i // 5 == j // 5
    return (i // 5 != j // 5 or (i % 5, j % 5) in ((0, 1), (2, 3))
            or (k in (0, 1) and hole(i, j)))


def indices():
    """第1表の追加成分と、第3表の正負2マスクを作る。"""
    pairs, single, rest = set(), {0, 1 << 5}, {0}
    holes = [set(), set()]
    for j in range(4, 15):
        single.add(1 << (15 + j))
    for j in range(30):
        if j < 15 or j - 15 in (0, 1, 2, 3, 5):
            rest.add(1 << j)
    for i in range(15):
        for j in range(15):
            if i < 4 or j not in (i, 4 + (i - 3) % 11):
                rest.add((1 << i) | (1 << (j + 15)))
    for s in range(2):
        base, other = 15 * s, 15 * (1 - s)
        for i, j in combinations(range(15), 2):
            q = ((1 << i) | (1 << j)) << base
            if hole(i, j):
                holes[s].add(q)
            else:
                pairs.add(q)
            if s == 0 or i // 5 == j // 5:
                rest.add(q)
            for k in range(15):
                if allow(i, j, k):
                    rest.add(q | (1 << (k + other)))
        for i, j, k in combinations(range(15), 3):
            if wide(i) == wide(j) == wide(k) or k <= 3:
                rest.add(((1 << i) | (1 << j) | (1 << k)) << base)
    # 両側とも対が欠損。rival_table の修正で、F を全 D0 にある対とし、残りを Z−F にする。
    double = {u | v for u in holes[0] for v in holes[1]}
    assert FIXED in pairs
    rest.update(z | (FIXED << 30) for z in double)
    assert (len(pairs), len(single), len(rest), len(double)) == (202, 13, 2047, 16)
    return sorted(pairs), sorted(single), sorted(rest), double


def lookup_add(x, pair_slot, short_slot, rest_id, double):
    """return (第1表の基点, 第3表の添字)。上位30点が負の残りを表す。"""
    if x in double:
        return pair_slot[FIXED], rest_id[x | (FIXED << 30)]
    if x.bit_count() <= 3:
        if x in rest_id:
            return short_slot[0], rest_id[x]
        for i in bits(x):
            t = 1 << i
            if t in short_slot and (x ^ t) in rest_id:
                return short_slot[t], rest_id[x ^ t]
    for i, j in combinations(bits(x), 2):
        t = (1 << i) | (1 << j)
        if t in pair_slot and (x ^ t) in rest_id:
            return pair_slot[t], rest_id[x ^ t]
    raise AssertionError(("no split", list(bits(x))))


def make_d():
    ds = sorted({x if x.bit_count() <= 3 else x ^ carry_d(x, 4)
                 for x in small_masks(15)})
    assert len(ds) == 1984
    idx = {x: i for i, x in enumerate(ds)}
    words = [None] * 4944
    for x in small_masks(15):
        t = 0 if x.bit_count() <= 3 else carry_d(x, 4)
        c = t.bit_length()
        w = c + (idx[x ^ t] << 10)
        assert 0 <= c < 5 and w < 1 << 21
        assert ds[w >> 10] | t == x and not (ds[w >> 10] & t)
        assert x.bit_count() > 3 or c == 0
        pos = rank(15, x)
        assert words[pos] is None
        words[pos] = w
    assert None not in words
    return ds, words


def make_a():
    pairs, short, rest, double = indices()
    base = [(d, a) for a in pairs for d in (0, 1, 2, 4, 8)] + [(0, a) for a in short]
    assert len(base) == 1023
    pair_slot = {a: 5 * i for i, a in enumerate(pairs)}
    short_slot = {a: len(pairs) * 5 + i for i, a in enumerate(short)}
    rest_id = {a: i for i, a in enumerate(rest)}
    words = [None] * 174437
    used, used_rest = set(), set()
    for x in small_masks(30):
        i, k = lookup_add(x, pair_slot, short_slot, rest_id, double)
        assert base[i][0] == 0
        c = base[i][1]
        if i >= 1010:
            # |D| <= |A| <= 3 のときだけ、専用の1項を使える。
            assert x.bit_count() <= 3
        else:
            assert i % 5 == 0 and i + 4 < 1010
            assert all(base[i + j] == (d, c) for j, d in enumerate((0, 1, 2, 4, 8)))
        pos, neg = rest[k] & MASK, rest[k] >> 30
        assert not pos & c and not neg & ~c
        assert (c ^ neg) | pos == x
        assert i < 1024 and k < 2048
        j = rank(30, x)
        assert words[j] is None
        words[j] = i | (k << 21)
        used.add(i)
        used_rest.add(k)
    assert None not in words
    print("A0 used bases", len(used), "of", len(pair_slot) + len(short_slot),
          "A1 used", len(used_rest), "of", len(rest))
    return base, rest, words, double


def test():
    ds, wd = make_d()
    base, rest, wa, double = make_a()
    seed = Random(146)
    B = [(-128, 127, (-128, 127)[i & 1], seed.randrange(-128, 128)) for i in range(46)]
    X = [plus(b, minus(B[PIV])) for b in B]
    bias = tuple(16 * b for b in B[PIV])
    t0 = [plus(bias, value(X, (P ^ d) | (a << 16))) for d, a in base]
    t1 = [minus(value(X, d)) for d in ds]
    t2 = [plus(value(X, (r & MASK) << 16), minus(value(X, (r >> 30) << 16))) for r in rest]

    def check(d, a):
        assert d.bit_count() == a.bit_count()
        x = (P ^ d) | (a << 16)
        w = wd[rank(15, d & 32767)] + wa[rank(30, a)]
        i, j, k = w & 1023, (w >> 10) & 2047, w >> 21
        d0, a0 = base[i]
        assert ds[j] | d0 == d & 32767
        assert (a0 ^ (rest[k] >> 30)) | (rest[k] & MASK) == a
        assert tuple(map(signed16, plus(t0[i], t1[j], t2[k]))) == value(B, x)

    sampled = 0
    for z in range(6):
        for _ in range(128):
            d = sum(1 << i for i in seed.sample(range(16), z))
            a = sum(1 << i for i in seed.sample(range(30), z))
            check(d, a)
            sampled += 1
    for a in double:
        for d in (0x8007, 0x00f0, 0x0071, 0x0072, 0x0074, 0x0078):
            check(d, a)
            sampled += 1
    print("n 46 local", (len(wd), len(wa)), "tables", (len(t0), len(t1), len(t2)),
          "total", len(t0) + len(t1) + len(t2), "sampled_products", sampled)


if __name__ == "__main__":
    test()
