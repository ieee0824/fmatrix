"""SPLIT.md §§2.1–2.2 の独立な有限検査。Python 3.10 以上、標準ライブラリのみ。

python3 tools/exploration/rivals/seventeenth/modes/check_split.py
python3 tools/exploration/rivals/seventeenth/modes/check_split.py --large

両表が定数でもよい。片側を空の列集合にする分割も実際に生成する。
異なる分割や幅から同じ行多重集合が出た場合、距離 0 の対は除く。
自由順だけを扱い、符号付き表示や行順固定の検査はしない。
"""

import argparse
from collections import Counter
from functools import lru_cache
from itertools import combinations, combinations_with_replacement, product
from math import gcd, isqrt


def check(ok, *detail):
    if not ok:
        raise AssertionError(detail)


def widths(m, include_one):
    return [(a, m // a) for a in range(1 if include_one else 2, isqrt(m) + 1)
            if m % a == 0]


def table_words(mask, length, unique, anchored):
    """各軸の多重集合を直接列挙。第 x 桁は値 x の出現数。"""
    bits = 1 if unique else 8
    letters = []
    x = mask
    while True:
        letters.append(1 << (bits * x))
        if not x:
            break
        x = (x - 1) & mask
    if anchored:
        # 列ごとの補数化で、相異なる第1候補の両表に 0 を含められる。
        return [1 + sum(c) for c in combinations(letters[:-1], length - 1)]
    choose = combinations if unique else combinations_with_replacement
    return [sum(c) for c in choose(letters, length)]


def family(k, shape, unique=False, anchored=False):
    """両軸に列を全通り配って、各軸の全多重集合を直積にする。

    U, V の台が交わらないので i+j = i|j。多項式の積を整数の積で
    一度に取れる。各度数は m < 256、相異なる場合は高々 1 で桁上りなし。
    """
    a, b = shape
    check(unique or a * b < 256, "packing", shape)
    check(not anchored or unique, "anchoring", shape)
    full = (1 << k) - 1
    splits = ((1 << i) - 1 for i in range(k + 1)) if anchored else range(full + 1)
    out = set()
    for mask in splits:
        # Reject a split before materializing EITHER side. In the 7 x 7
        # test assigning all 6 columns to one table used to request
        # C(64, 7) words although the opposite table has just one value.
        if unique and ((1 << mask.bit_count()) < a or (1 << (full ^ mask).bit_count()) < b):
            continue
        left = table_words(mask, a, unique, anchored)
        if not left:
            continue
        right = table_words(full ^ mask, b, unique, anchored)
        out.update(x * y for x in left for y in right)
    return out


def literal_family(k, shape):
    """最小例のみ。表の一対ずつ実際に連結し、整数積による生成も検査。"""
    a, b = shape
    labels = range(1 << k)
    result = set()
    for mask in labels:
        left = [x for x in labels if x & mask == x]
        right = [x for x in labels if x & mask == 0]
        for xs in combinations_with_replacement(left, a):
            for ys in combinations_with_replacement(right, b):
                freq = Counter(i | j for i in xs for j in ys)
                result.add(int.from_bytes(bytes(freq[i] for i in labels), "little"))
    return result


def unpack(h, k):
    return h.to_bytes(1 << k, "little")


def distance(p, q, k):
    return sum(abs(i - j) for i, j in zip(unpack(p, k), unpack(q, k))) // 2


def direct(f, g, k, m):
    """二つの全候補族を直接比較。同一の多重集合は比較から外す。"""
    def unary(c):
        return sum(((1 << v) - 1) << (i * m)
                   for i, v in enumerate(unpack(c, k)))

    best = (m, m, m << 8)  # 全行 0 と、全行が値 1 の候補
    right = [(q, unary(q)) for q in g]
    for p in f:
        x = unary(p)
        for q, y in right:
            d = (x ^ y).bit_count() // 2
            if 0 < d < best[0]:
                best = (d, p, q)
                if d == 1:
                    return best
    return best


@lru_cache(maxsize=None)
def offsets(k, d):
    """行 d 本を別の値に置く差を全列挙。出入りを相殺した後の台は互いに素。"""
    units = [1 << (8 * i) for i in range(1 << k)]
    result = []
    for src in combinations_with_replacement(units, d):
        loss = sum(src)
        others = [i for i in units if i not in src]
        for dst in combinations_with_replacement(others, d):
            result.append(sum(dst) - loss)
    return result


def nearest(f, g, k, m, previous):
    """小さい次元ですでに得た実例の距離未満を、行の置換数順に全て検査。

    列を 0 で埋めれば前の実例も今の候補。式 (3a) はここでは使わない。
    P + offset = Q なら各桁で P_i + offset_i = Q_i が必要十分。
    その差の絶対値は m+d < 256 なので、下位桁から順に法 256 で確かめられる。
    """
    if k == 1:
        return direct(f, g, k, m)
    bound, x, y = previous
    check(x in f and y in g and x != y, "embedding", k, m, previous)
    if bound == 1:
        return previous
    check(m + bound - 1 < 256, "offset range", k, m, bound)
    flip = len(f) > len(g)
    if flip:
        f, g = g, f
    for d in range(1, bound):
        steps = offsets(k, d)
        for p in f:
            for step in steps:
                q = p + step
                if q in g:
                    return (d, q, p) if flip else (d, p, q)
    return previous


def expected(k, f, g):
    """比較対象の命題のみ。この値は候補生成にも探索の打切りにも渡さない。"""
    m = f[0] * f[1]
    delta = min(gcd(i, j) for i in f for j in g)
    if k == 1:
        return delta
    h = min(m // (gcd(p, y[0]) * gcd(p, y[1]))
            for x, y in ((f, g), (g, f)) for p in x)
    ans = min(delta, 2 * h)
    # gcd(p,q) gcd(p,r) = gcd(p²,pq,pr,qr) = p gcd(p,q,r,m/p).
    common = gcd(*f, *g)
    check(h == min(*f, *g) // common, "H", f, g, h)
    check(ans == min(delta, 2 * min(*f, *g) // common), "reduced", f, g)
    if f == g:
        t = gcd(*f)
        check(ans == min(t, 2 * min(f) // t), "same shape", f)
    return ans


def check_distinct(k, m, left, right, stats, tag):
    """P は単純な行集合、Q は台だけを保持。共通行数がそのまま最大一致数。"""
    for a, ps in left.items():
        if not ps or min(a) < 2:
            continue
        for b, qs in right.items():
            s = min(*a, *b)
            if s < 2:
                continue
            overlap = max(((p & q).bit_count() for p in ps for q in qs if p != q),
                          default=-1)
            if overlap == -1:
                continue
            got = m - overlap
            if 2 * got < s:
                witness = next((p, q) for p in ps for q in qs
                               if p != q and (p & q).bit_count() == overlap)
                raise AssertionError(("§2.1", k, m, a, b, got, witness))
            stats[tag] += 1
            stats["simple tight"] += got == (s + 1) // 2


def check_multisets(m, by_columns, stats):
    """穏当な範囲では Q の重複を含む全族を実際に列挙する。"""
    best = {}
    for k, shapes in enumerate(by_columns, 1):
        fs = {a: family(k, a) for a in shapes}
        for a, f in fs.items():
            stats["families"] += 1
            stats["histograms"] += len(f)
            if (k <= 2 and m <= 8) or (k == 3 and m <= 5):
                check(f == literal_family(k, a), "generation", m, k, a)
        for a, b in combinations_with_replacement(shapes, 2):
            pair = nearest(fs[a], fs[b], k, m, best.get((a, b)))
            d, x, y = pair
            check(x in fs[a] and y in fs[b] and x != y and distance(x, y, k) == d,
                  "witness", m, k, a, b, pair)
            if k > 1 and len(fs[a]) * len(fs[b]) <= 30000:
                check(d == direct(fs[a], fs[b], k, m)[0], "direct", m, k, a, b)
            want = expected(k, a, b)
            check(d == want, "§2.2", m, k, a, b, d, want,
                  tuple(unpack(x, k)), tuple(unpack(y, k)))
            best[a, b] = pair
            stats[f"minimum k={k}"] += 1
            stats["unequal shapes"] += a != b
            if k >= 2 and d < min(gcd(i, j) for i in a for j in b):
                stats["second term wins"] += 1
                stats["second term wins unequal"] += a != b
        if m <= 1 << k:
            simple, supports = {}, {}
            for a, f in fs.items():
                if min(a) < 2:
                    continue
                supports[a] = {sum(1 << i for i, x in enumerate(unpack(h, k)) if x)
                               for h in f}
                simple[a] = family(k, a, unique=True)
                check(simple[a] == {z for z in supports[a] if z.bit_count() == m},
                      "distinct generation", m, k, a)
            check_distinct(k, m, simple, supports, stats, "simple vs arbitrary")


def check_both_simple(k, m, shapes, stats):
    """大きな k での追加検査。両方が相異なる場合に限る。

    P の列の順を替え、ある 1 行を全 0 にする列反転を P,Q に共通に施す。
    Q は全列分割・全行集合を取るので、P の分割は各サイズで先頭列だけ、
    各軸は 0 を含むものだけで全ての対の距離をカバーする。
    """
    fs = {a: family(k, a, unique=True) for a in shapes}
    anchors = {a: family(k, a, unique=True, anchored=True) for a in shapes}
    for a in shapes:
        check(anchors[a] and anchors[a] <= fs[a], "anchor", k, m, a)
    check_distinct(k, m, anchors, fs, stats, "both simple")


def check_sharp(limit, stats):
    """§2.1 の達成例を独立な二表から生成し、同じ四つ組に戻して比較する。"""
    for s in range(2, limit + 1):
        q, p = s // 2 + 1, (s + 1) // 2
        xy = list(product(range(q), range(2)))
        xy.remove((0, 1))
        zw = list(product(range(2), range(p)))
        f = Counter((x, y, z, w) for (x, y), (z, w) in product(xy, zw))
        g = Counter((x, y, z, w) for (x, z), (y, w) in product(xy, zw))
        check(min(len(xy), len(zw)) == s and
              len(f) == len(g) == len(xy) * len(zw) and
              (f - g).total() == (g - f).total() == (s + 1) // 2,
              "sharp", s)
        stats["sharp constructions"] += 1


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--large", action="store_true")
    large = parser.parse_args().large
    stats = Counter()
    # k=1,2 は全ての m。k=3 の中規模では 1×m のみ除外する。
    end, all3, end3 = (84, 12, 32) if large else (36, 8, 16)
    for m in range(1, end + 1):
        by_columns = [widths(m, True)] * 2
        if m <= end3:
            by_columns.append(widths(m, m <= all3))
        if m == 9 or (large and m in (12, 16)):
            by_columns.append(widths(m, False))
        check_multisets(m, by_columns, stats)
    check_multisets(216, [[(12, 18)]] * 2, stats)
    for m in ((9, 12, 15, 16, 18, 20, 21, 24, 28, 32) if large else (12, 24)):
        shapes = [(a, b) for a, b in widths(m, False) if 3 <= a <= 4 and b <= 8]
        check_both_simple(5, m, shapes, stats)
    for a, b in (combinations_with_replacement(range(5, 9), 2) if large else [(7, 7)]):
        check_both_simple(6, a * b, [(a, b)], stats)
    check_sharp(48 if large else 16, stats)
    check(stats["second term wins unequal"] > 0 and stats["simple tight"] > 0,
          "coverage")
    print("PASS", "large" if large else "default")
    for label, count in sorted(stats.items()):
        print(label, count)


if __name__ == "__main__":
    main()
