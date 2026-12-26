"""固定の次数群を仮定しない、重み16、5交換以内の3表。

python3 -B ball.py
左右の全局所マスクを独立に調べる。巨大な直積は作らない。
"""
from itertools import combinations
from math import comb
from random import Random


def bits(x):
    while x:
        b = x & -x
        yield b.bit_length() - 1
        x ^= b


def one(x):
    return x & -x


def two(x):
    assert x.bit_count() >= 2
    return one(x) | one(x ^ one(x))


def masks(n, k):
    for s in combinations(range(n), k):
        yield sum(1 << i for i in s)


def small_masks(n):
    for k in range(6):
        yield from masks(n, k)


def blocks(*sizes):
    start = 0
    for s in sizes:
        yield ((1 << s) - 1) << start
        start += s


def in_pair(x, groups):
    for g in groups:
        if (x & g).bit_count() >= 2:
            return two(x & g)
    return 0


def carry_d(x, e):
    """先頭 e 点から高々1点を第一表へ。3点の場合は同側対を残す。"""
    y = x & ((1 << e) - 1)
    if y.bit_count() == 3:
        return y ^ in_pair(y, blocks(e // 2, e - e // 2))
    return one(y)


def families_12():
    """rival_table の提案。h[k] は指定12点上の k 点以下に対する残し方。"""
    h = [{0} for _ in range(6)]
    h[2].update(1 << i for i in range(11))
    halves = tuple(blocks(6, 6))
    h[3].update(1 << i for i in range(6))
    h[3].update(x for x in masks(12, 2) if any(x & g == x for g in halves))
    h[4].update(h[3])
    h[5].update(h[3])
    thirds = tuple(blocks(4, 4, 4))
    for x in masks(12, 3):
        c = [(x & g).bit_count() for g in thirds]
        if 3 in c:
            h[4].add(x)
        elif 2 in c and c[(c.index(2) + 1) % 3] == 1:
            h[4].add(x)
            h[5].add(x)
    for x in masks(12, 4):
        c = [(x & g).bit_count() for g in thirds]
        if 4 in c or c.count(2) == 2 or (3 in c and c[c.index(3) - 1] == 1):
            h[5].add(x)
    assert [len(z) for z in h] == [1, 1, 12, 37, 121, 268]
    return h


def carry_12(h, x):
    y = x & 4095
    family = h[5 - (x >> 12).bit_count()]
    if y in family:
        return 0
    for i in bits(y):
        if (y ^ (1 << i)) in family:
            return 1 << i
    raise AssertionError(x)


G23 = tuple(blocks(6, 6, 6, 5))


def carry_23(x):
    if x.bit_count() <= 3:
        return 0
    return in_pair(x, G23) or (x & G23[-1])


LEFT29, RIGHT29 = blocks(14, 15)
E29 = tuple(blocks(5, 5, 4, 5, 5, 5))


def carry_29(x):
    a, b = x & LEFT29, x & RIGHT29
    k = x.bit_count()
    if k <= 1:
        return 0
    u, v = (a, b) if a.bit_count() >= b.bit_count() else (b, a)
    if k == 2:
        return x if not v else 0
    if k == 3:
        return two(u)
    if k == 4:
        if u.bit_count() == 2:
            return b  # 14点側の全対を残せる
        if v:
            return two(u)
        return u ^ in_pair(u, E29)
    assert k == 5
    if v.bit_count() == 2:
        return v
    if v:
        return u ^ in_pair(u, E29)
    return two(u)


def rank(n, x):
    """重み順、同じ重みでは数値昇順 (colex)。0から連続。"""
    return (sum(comb(n, k) for k in range(x.bit_count()))
            + sum(comb(p, j) for j, p in enumerate(bits(x), 1)))


class Local:
    """変換表一つ。保存するのは uint32 word[rank] と2組の逆引きマスク。"""
    def __init__(self, n, carry, stride, shift):
        self.n = n
        self.count = sum(comb(n, k) for k in range(6))
        self.word = [None] * self.count
        self.carry, self.rest = [], []
        seen0, seen1 = {}, {}
        for x in small_masks(n):
            c = carry(x)
            assert not c & ~x
            r = x ^ c
            if c not in seen0:
                seen0[c] = len(self.carry)
                self.carry.append(c)
            if r not in seen1:
                seen1[r] = len(self.rest)
                self.rest.append(r)
            j = rank(n, x)
            assert 0 <= j < self.count and self.word[j] is None
            self.word[j] = stride * seen0[c] + (seen1[r] << shift)
        assert None not in self.word
        assert len(self.rest) <= 1 << 11
        assert stride * len(self.carry) <= 1 << 10
        # 逆変換を別の走査で検査。左の一時変換表はこれ以降不要にできる。
        for x in small_masks(n):
            w = self.lookup(x)
            i, j = (w & 1023) // stride, w >> shift
            assert (w & 1023) % stride == 0
            c, r = self.carry[i], self.rest[j]
            assert (c | r) == x and (c & r) == 0

    def lookup(self, x):
        if x < 0 or x >> self.n or x.bit_count() > 5:
            raise ValueError("outside local dictionary")
        return self.word[rank(self.n, x)]


def find_center(rows, n, radius=5, budget=None):
    """返り値 (中心またはNone, 探索ノード数)。打切りは例外で明示する。"""
    rows = tuple(dict.fromkeys(rows))
    if not rows or any(x < 0 or x >> n or x.bit_count() != 16 for x in rows):
        raise ValueError("expected nonempty family of 16-subsets")
    anchor = rows[0]
    if any((x & ~anchor).bit_count() > 2 * radius for x in rows):
        return None, 0
    order = sorted(range(n), key=lambda j: -sum((x >> j) & 1 for x in rows))
    modal = sum(1 << j for j in order[:16])
    if all((x & ~modal).bit_count() <= radius for x in rows):
        return modal, 0
    visited = set()

    def visit(p):
        if p in visited:
            return None
        if budget is not None and len(visited) >= budget:
            raise RuntimeError("center search budget exhausted")
        visited.add(p)
        left = radius - (p & ~anchor).bit_count()
        y = max(rows, key=lambda x: (x & ~p).bit_count())
        dist = (y & ~p).bit_count()
        if dist <= radius:
            return p
        if dist > radius + left:
            return None
        # 真の解へ単調に進む枝があれば、初期行からの距離も毎回1増える。
        drop = list(bits(p & ~y))[:radius + 1]
        take = list(bits(y & ~p))[:radius + 1]
        for i in drop:
            for j in take:
                q = p ^ (1 << i) ^ (1 << j)
                if (q & ~anchor).bit_count() == radius - left + 1:
                    ans = visit(q)
                    if ans is not None:
                        return ans
        return None

    return visit(anchor), len(visited)


def value(B, x):
    return tuple(sum(B[i][j] for i in bits(x)) for j in range(4))


def plus(*rows):
    return tuple(sum(col) for col in zip(*rows))


def minus(v):
    return tuple(-b for b in v)


def signed16(x):
    return (x + 32768) % 65536 - 32768


def test(n, width=32):
    # 行列ごとの並べ替え後に P={0,...,15}。pivot は局所マスクから除く。
    p, d, a, e, carry = {40: (39, 16, 23, 8, carry_23),
                        45: (15, 15, 29, 4, carry_29)}[n]
    P = (1 << 16) - 1
    assert width == 32 or (width == 31 and n == 40)
    if width == 31:
        e = 12
        h = families_12()
        D = Local(d, lambda x: carry_12(h, x), 1, 10)
    else:
        D = Local(d, lambda x: carry_d(x, e), 1, 10)
    shift = width - 11
    A = Local(a, carry, len(D.carry), shift)
    base = [P ^ c ^ (u << 16) for u in A.carry for c in D.carry]
    assert len(base) <= 1024
    assert len(D.carry) == e + 1
    assert len(D.rest) == (1023 if width == 31 else (1664 if n == 40 else 1866))
    assert len(D.rest) <= 1 << (shift - 10)
    assert len(A.carry) == (61 if n == 40 else 197)
    assert len(A.rest) <= (2048 if n == 40 else 1990)
    # 全ての局所添字を組み合わせても、桁上がりと逆変換の混線はない。
    assert max(D.word) + max(A.word) < 2**width
    assert max(w & 1023 for w in D.word) + max(w & 1023 for w in A.word) < 1024
    for i, x in enumerate(base):
        assert x == (P & ~D.carry[i % len(D.carry)]) | (A.carry[i // len(D.carry)] << 16)
    seed = Random(106 + n)
    B = [(-128, 127, (-128, 127)[i & 1], seed.randrange(-128, 128)) for i in range(n)]
    X = [plus(row, minus(B[p])) for row in B]
    bias = tuple(16 * b for b in B[p])
    t0 = [plus(bias, value(X, x)) for x in base]
    t1 = [minus(value(X, x)) for x in D.rest]
    t2 = [value(X, x << 16) for x in A.rest]
    cases = 0
    for z in range(6):
        for _ in range(128):
            dd = sum(1 << i for i in seed.sample(range(16), z))
            aa = sum(1 << i for i in seed.sample(range(16, n), z))
            x = (P ^ dd) | aa
            w = D.lookup(dd & ((1 << d) - 1)) + A.lookup((aa >> 16) & ((1 << a) - 1))
            i, j, k = w & 1023, (w >> 10) & ((1 << (shift - 10)) - 1), w >> shift
            y = (base[i] ^ D.rest[j] ^ (A.rest[k] << 16)) & ~(1 << p)
            y |= (16 - y.bit_count()) << p
            assert y == x
            assert tuple(map(signed16, plus(t0[i], t1[j], t2[k]))) == value(B, x)
            cases += 1
    support = sum(comb(16, k) * comb(n - 16, k) for k in range(6))
    print("n", n, "bits", width, "local", (D.count, A.count), "carry", (len(D.carry), len(A.carry)),
          "tables", (len(base), len(t1), len(t2)), "total", len(base) + len(t1) + len(t2),
          "radius_ball", support, "sampled_products", cases)


def check_center():
    P = (1 << 16) - 1
    # 先頭行と頻度同点時の先頭候補がともに失敗するよう、0と16を交換。
    rows = [P ^ (1 << i) ^ (1 << 16) for i in range(1, 6)]
    rows += [P ^ 1 ^ (1 << j) for j in range(16, 24)]
    rows.append(P ^ 2 ^ (1 << 18))

    def swap(x):
        return x ^ ((1 << 16) | 1) if (x ^ (x >> 16)) & 1 else x

    rows = list(map(swap, rows))
    center, count = find_center(rows, 24, radius=1)
    assert center is not None and count > 0
    assert all((row & ~center).bit_count() <= 1 for row in rows)
    assert find_center([P, P ^ 7 ^ (7 << 16)], 19, radius=1)[0] is None
    print("center test visited", count)


if __name__ == "__main__":
    check_center()
    test(40)
    test(40, 31)
    test(45)
    assert sum(comb(13, k) for k in range(6)) == 2380
