"""行順を保つ2参照方式。小規模な入力と二部グラフの照合用。"""
from collections import defaultdict
from random import Random

M = (1 << 48) - 1
U = M // 4095
BIAS = 2052
END = (1 << 16) - 1
FINAL = 1 << 31
RANK = [tuple(v for v in range(512) if v.bit_count() == k) for k in range(10)]


def pack(v):
    return sum(x << (12 * i) for i, x in enumerate(v))


def fold(v):
    assert -M <= v <= 2 * M
    return (v + (v >> 48)) & M


def cover(edges):
    """最大マッチングと同サイズの頂点被覆を構成する。"""
    graph = defaultdict(set)
    for b, c in edges:
        graph[b].add(c)
    match = {}

    def augment(b, seen):
        for c in graph[b]:
            if c not in seen:
                seen.add(c)
                if c not in match or augment(match[c], seen):
                    match[c] = b
                    return True
        return False

    for b in graph:
        augment(b, set())
    left = set(graph).difference(match.values())
    right = set()
    queue = list(left)
    while queue:
        b = queue.pop()
        for c in graph[b]:
            if match.get(c) == b or c in right:
                continue
            right.add(c)
            assert c in match
            if match[c] not in left:
                left.add(match[c])
                queue.append(match[c])
    chosen = (set(graph) - left, right)
    assert len(chosen[0]) + len(chosen[1]) == len(match)
    assert len(set(match.values())) == len(match)
    assert all(b in chosen[0] or c in chosen[1] for b, c in edges)
    return chosen


def rep(side, mask, w):
    sign = mask >> (w - 1)
    u = mask ^ ((1 << w) - 1) if sign else mask
    return (side << (w - 1)) | u, sign


def plan(n, w, rows):
    """右の値に依存しない変換。返すのは4 B/行とR個の置換のみ。"""
    a = n - 1 - 2 * w
    assert a > 0 and (n < 32 or a >= 8)
    rsize = 1 << w
    triples = []
    edges = defaultdict(set)
    for row in rows:
        assert row.bit_count() == 16 and row >> n == 0
        x = row & ((1 << a) - 1)
        b = (row >> a) & (rsize - 1)
        c = (row >> (a + w)) & (rsize - 1)
        triples.append((x, b, c))
        edges[x].add((b, c))
    covers = {x: cover(e) for x, e in edges.items()}
    last = {}
    last_base = [-1] * rsize
    links = []
    for j, (x, b, c) in enumerate(triples):
        side = int(b not in covers[x][0])
        target, residual = (b, c) if side == 0 else (c, b)
        assert target in covers[x][side]
        key = x, side, target
        last[key] = j
        raw, sign = rep(1 - side, residual, w)
        last_base[raw] = j
        links.append((key, raw, sign))
    assert len(last) == sum(len(l) + len(r) for l, r in covers.values())
    perm = [0] * rsize
    for slot, raw in enumerate(sorted(range(rsize), key=last_base.__getitem__)):
        perm[raw] = slot
        assert last_base[raw] <= len(rows) - rsize + slot
    code = []
    for i, ((key, raw, sign), row) in enumerate(zip(links, rows)):
        x, side, target = key
        word = perm[raw] | (sign << w)
        if last[key] != i:
            word |= last[key] << (w + 1)
            assert word < FINAL
        else:
            word |= FINAL | (target << (w + 1))
            if n == 32:
                low = x & ((1 << (a - 8)) - 1)
                top = (x >> (a - 8)) | ((row >> 31) << 8)
                index = RANK[top.bit_count()].index(top)
                word |= (low << (2 * w + 1)) | (index << 24)
            else:
                word |= x << (2 * w + 1)
        assert 0 <= word < (1 << 32)
        code.append(word)
    return code, perm


def compute(n, w, code, perm, b, parts):
    """first/second は出力 int32×4 の前半・後半を64bitずつ使う。"""
    a = n - 1 - 2 * w
    rsize, m = 1 << w, len(code)
    assert rsize <= m <= END
    tail, half = m - rsize, rsize >> 1
    first, second = [0] * m, [0] * m
    base = pack(b[-1])
    delta = [pack(v) - base for v in b[:-1]]
    constant = 16 * base + BIAS * U
    for side in (0, 1):
        off = a + side * w
        t = sum(delta[off:off + w])
        h = (t - (t & 1) * M) // 2
        constant += h
        for u in range(half):
            raw = side * half + u
            if not u:
                d = (-h) % M
            else:
                bit = u & -u
                prev = second[tail + perm[raw ^ bit]] & M
                d = fold(prev + delta[off + bit.bit_length() - 1])
            second[tail + perm[raw]] = (raw << 48) | d
    constant %= M

    def read_final(word):
        assert word & FINAL
        target = (word >> (w + 1)) & (rsize - 1)
        raw = second[tail + (word & (rsize - 1))] >> 48
        other = raw >> (w - 1)
        if n == 32:
            low = (word >> (2 * w + 1)) & ((1 << (a - 8)) - 1)
            weight = (raw & (half - 1)).bit_count()
            if (word >> w) & 1:
                weight = w - weight
            k = 16 - weight - target.bit_count() - low.bit_count()
            top = RANK[k][(word >> 24) & 127]
            x = low | ((top & 255) << (a - 8))
        else:
            x = (word >> (2 * w + 1)) & ((1 << a) - 1)
        partner, sign = rep(1 - other, target, w)
        return x, perm[partner], sign

    if not parts:
        # A の順に連結リストを辿る。高16bitの先頭情報は最後まで保持。
        assert (1 << a) <= m
        for i in range(1 << a):
            first[i] = END << 48
        for i, word in enumerate(code):
            if word & FINAL:
                x, slot, sign = read_final(word)
                nxt = first[x] >> 48
                first[i] = (first[i] & ~M) | (slot << 17) | (sign << 16) | nxt
                first[x] = (first[x] & M) | (i << 48)
        val, prev = constant, 0
        made = 0
        for j in range(1 << a):
            x = j ^ (j >> 1)
            if j:
                bit = x ^ prev
                v = delta[bit.bit_length() - 1]
                val = fold(val + (v if bit & x else -v))
            prev = x
            i = first[x] >> 48
            while i != END:
                rec = first[i]
                slot = (rec >> 17) & (rsize - 1)
                d = second[tail + slot] & M
                nxt = rec & END
                first[i] = (rec & ~M) | fold(val - d if (rec >> 16) & 1 else val + d)
                made += 1
                i = nxt
        assert made == sum(bool(word & FINAL) for word in code)
    else:
        # A を常駐の小表に分割。出力後半8 Bのうち、Dに使わない行へ。
        assert sum(parts) == a and sum(1 << p for p in parts) <= tail
        off = pos = 0
        for p in parts:
            second[pos] = constant if not off else 0
            for u in range(1, 1 << p):
                bit = u & -u
                second[pos + u] = fold(second[pos + (u ^ bit)] +
                                       delta[off + bit.bit_length() - 1])
            off += p
            pos += 1 << p
        for i, word in enumerate(code):
            if word & FINAL:
                x, slot, sign = read_final(word)
                d = second[tail + slot] & M
                val = -d if sign else d
                pos = 0
                for p in parts:
                    val = fold(val + second[pos + (x & ((1 << p) - 1))])
                    pos += 1 << p
                    x >>= p
                first[i] = val

    # 出力時は word と出力用領域の2語だけを読む。以後の参照を破壊しない。
    answer = []
    for i, word in enumerate(code):
        p = i if word & FINAL else word >> (w + 1)
        d = tail + (word & (rsize - 1))
        assert i <= p < m and i <= d < m
        assert first[p] >= 0 and second[d] >= 0
        v = second[d] & M
        z = (first[p] & M) + (-v if (word >> w) & 1 else v)
        y = z + (z >> 48)
        answer.append(tuple(((y >> (12 * c)) & 4095) - BIAS for c in range(4)))
        first[i] = second[i] = -1
    return answer


def main():
    rng = Random(716)
    left, right = cover([(0, 0), (0, 1), (0, 2), (1, 0), (2, 0)])
    assert left == {0} and right == {0}
    assert max(map(len, RANK)) == 126
    cases = [(20, 6, 131, ()), (28, 9, 515, ()), (32, 10, 2051, ()), (32, 11, 2051, ()),
             (28, 7, 325, (6, 7)), (32, 8, 647, (7, 8)), (32, 10, 1121, (5, 6))]
    for n, w, m, parts in cases:
        rows = []
        for i in range(m):
            if i % 5 == 2:
                rows.append(rows[i // 3])
            else:
                rows.append(sum(1 << j for j in rng.sample(range(n), 16)))
        code, perm = plan(n, w, rows)
        lo, hi = (-128,) * 4, (127,) * 4
        for b in ([lo] * n, [hi] * n, [lo] * (n - 1) + [hi],
                  [hi] * (n - 1) + [lo],
                  [tuple(rng.randrange(-128, 128) for _ in range(4)) for _ in range(n)]):
            answer = compute(n, w, code, perm, b, parts)
            for row, values in zip(rows, answer):
                expected = tuple(sum(b[j][c] for j in range(n) if (row >> j) & 1)
                                 for c in range(4))
                assert values == expected
        print('OK', n, w, m, parts, 'compound', sum(bool(t & FINAL) for t in code))


if __name__ == '__main__':
    main()
