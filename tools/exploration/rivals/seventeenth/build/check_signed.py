"""SIGNED.md の符号生成・復号と全 int8 入力に対するレーン範囲を検査する。"""

from itertools import combinations


FULL = (1 << 128) - 1
Z = 1 << 127
SINGLES = [1 << k for k in range(128)]
SMALL = {0, *SINGLES, *(x | y for x, y in combinations(SINGLES, 2))}
assert len(SMALL) == 8257


# 係数を 16 進の各桁に置く。一致を調べる式の各係数差は絶対値 16 未満。
# 最下位から法 16 を取れば、整数として等しいことが全列の係数一致を意味する。
SPREAD = [sum(1 << (4 * j) for j in range(8) if x >> j & 1)
          for x in range(256)]


def linear(mask):
    out = 0
    while mask:
        shift = ((mask & -mask).bit_length() - 1) & ~7
        out |= SPREAD[(mask >> shift) & 255] << (4 * shift)
        mask &= ~(255 << shift)
    return out


class Check:
    def __init__(self, name, table):
        assert len(table) == len(set(table)) == 256
        assert all(0 <= m <= FULL for m in table)
        self.name = name
        self.u = [linear(m) for m in table]
        self.codes = set()
        self.rows = set()
        self.limits = {}
        for m in table:
            self.bound("table", m.bit_count())

    def bound(self, step, positive, negative=0):
        # 正の係数和と負の係数の絶対値の和。列ごとに端点を選べば両端を達成。
        assert min(positive, negative) >= 0
        lo = -128 * positive - 127 * negative
        hi = 127 * positive + 128 * negative
        assert -32768 <= lo <= hi <= 32767, (self.name, step, lo, hi)
        a, b = self.limits.get(step, (lo, hi))
        self.limits[step] = min(a, lo), max(b, hi)

    def emit(self, i, j, row, value):
        code = (i << 8) | j
        assert 0 <= i < 256 and 0 <= j < 256 and code not in self.codes
        assert 0 <= row <= FULL and value == linear(row), (self.name, i, j)
        self.codes.add(code)
        self.rows.add(row)
        self.bound("out", row.bit_count())

    def finish(self, unique, duplicates, max_weight, keep=SMALL):
        counts = len(self.rows), len(self.codes) - len(self.rows)
        assert counts == (unique, duplicates), (self.name, counts)
        assert keep <= self.rows and SMALL <= self.rows
        assert self.limits["out"] == (-128 * max_weight, 127 * max_weight)
        ranges = " ".join(f"{k}=[{a},{b}]" for k, (a, b) in self.limits.items())
        print(self.name, "codes/unique/duplicates", len(self.codes), *counts, ranges)
        return self.rows


def graph_table(with_z):
    edges = [x | y for start in range(0, 126, 3)
             for x, y in combinations(SINGLES[start:start + 3], 2)]
    if with_z:
        edges.extend(SINGLES[126] | SINGLES[j] for j in (0, 3))
        return [0] + SINGLES[:127] + edges
    return [0] + SINGLES + edges + [SINGLES[126] | SINGLES[127]]


def plus_pairs(table):
    k = table.index(0)
    yield k, k, 0
    for i, j in combinations(range(256), 2):
        if not (table[i] & table[j]):
            yield i, j, table[i] | table[j]


def ordinary():
    table = graph_table(False)
    c = Check("sum", table)
    for i, j, x in plus_pairs(table):
        c.emit(i, j, x, c.u[i] + c.u[j])
    return c.finish(32050, 211, 4)


def center(keep):
    a = (1 << 63) - 1
    h = FULL ^ a
    src = graph_table(False)[1:]
    table = [m for m in src if m & h] + [0] + [m for m in src if m & a]
    assert table.index(0) == 129
    c = Check("center", table)
    uh = linear(h)
    t = [2 * v - uh for v in c.u]
    c.bound("H", h.bit_count())
    c.bound("2H", 2 * h.bit_count())
    for m in table:
        common = (m & h).bit_count()
        c.bound("2U", 2 * m.bit_count())
        c.bound("T", 2 * m.bit_count() - common, h.bit_count() - common)

    def send(i, j, row):
        sub = i > j or j == 0
        if sub:
            raw = c.u[i] - c.u[j]
            c.bound("raw", (table[i] & ~table[j]).bit_count(),
                    (table[j] & ~table[i]).bit_count())
            value = raw + uh
            pair = t[i] - t[j]
        else:
            value = c.u[i] + c.u[j]
            c.bound("raw", row.bit_count())
            pair = t[i] + t[j]
        c.emit(i, j, row, value)
        assert pair == 2 * (linear(row) - uh)
        c.bound("pairT", 2 * (row & ~h).bit_count(), 2 * (h & ~row).bit_count())
        twice = pair + 2 * uh
        assert twice % 2 == 0 and twice >> 1 == value
        c.bound("2out", 2 * row.bit_count())

    for i, j, x in plus_pairs(table):
        send(i, j, x)
    for i in range(129, 256):
        for j in range(130):
            x = table[i] | (h & ~table[j])
            if i == j:
                send(0, 0, x)
            else:
                send(i, j, x)
    c.finish(48560, 211, 67, keep)


def add_z(keep):
    table = graph_table(True)
    c = Check("sum+Z", table)
    z = linear(Z)
    for p, q, x in plus_pairs(table):
        for i, j, row in ((p, q, x), (q, p, x | Z) if p != q else (255, 255, Z)):
            raw = c.u[i] + c.u[j] if i != j else 0
            assert raw == linear(x)
            c.bound("raw", x.bit_count())
            c.emit(i, j, row, raw + (z if i > j or i == 255 else 0))
    return c.finish(64074, 434, 5, keep)


def four_groups(with_z):
    edges, groups = [], []
    for g in range(4):
        start = int(with_z and g == 3)
        nodes = range(start, 16)
        offset = 16 * g - start
        groups.append(sum(3 << (2 * (x + offset)) for x in nodes))
        for x, y in combinations(nodes, 2):
            if (x + y) % 16 not in (0, 1, 3, 7):
                continue
            if not with_z and g < 2 and (x, y) == (1, 2):
                continue
            edges.append((x + offset, y + offset))
    if with_z:
        groups.extend([groups[0] | groups[1], groups[0] | groups[2]])
    assert len(edges) == 122 - int(with_z)
    return edges, groups


def bipartite():
    edges = []
    for x in range(1, 32):
        for d in (0, 1, 3, 7):
            edges.append((x - 1, 31 + ((x + d) % 32)))
    edges.extend((31 + i, 31 + j) for i, j in ((0, 1), (3, 7), (2, 13)))
    return edges, []


def signs(table):
    # 生成側は 128 ビットの集合演算だけで使用する非順序対を決める。
    yield 0, 0, 0, False
    for p, q in combinations(range(256), 2):
        a, b = table[p], table[q]
        if not (a & b):
            yield p, q, a | b, False
        elif a & b == a:
            yield p, q, b ^ a, True
        else:
            assert a & b != b


def endpoints(q):
    assert 128 <= q <= 254
    k = q - 128
    if k < 124:
        a = k >> 2
        b = 31 + ((a + (1 << (k & 3))) & 31)
    else:
        a, b = ((31, 32), (34, 38), (33, 44))[k - 124]
    return a, b


def sub_bipartite(p, q):
    if q == 255:
        return True
    if not (1 <= p <= 126 and 128 <= q <= 254):
        return False
    return (p - 1) >> 1 in endpoints(q)


def flags(p):
    if p <= 126:
        return 1 << ((p - 1) // 32)
    if p == 127:
        return 16
    if p < 249:
        return 1 << ((p - 128) // 31)
    return (1, 2, 4, 8, 3, 5, 31)[p - 249]


def sub_groups(p, q, edges):
    if p == 0:
        return False
    if q >= 249:
        return flags(p) & ~flags(q) == 0
    return p <= 126 and q >= 128 and (p - 1) >> 1 in edges[q - 128]


def signed(name, spec, unique, duplicates):
    edges, groups = spec
    with_z = name != "signed"
    n = 127 if with_z else 128
    masks = [(3 << (2 * x)) | (3 << (2 * y)) for x, y in edges]
    table = [0] + SINGLES[:n] + masks + groups + [(1 << n) - 1]
    c = Check(name, table)
    z = linear(Z)
    for p, q, x, minus in signs(table):
        if not with_z:
            i, j = (q, p) if minus else (p, q)
            c.emit(i, j, x, c.u[i] - c.u[j] if i > j else c.u[i] + c.u[j])
            continue
        for i, j, row in ((p, q, x), (q, p, x | Z) if p != q else (255, 255, Z)):
            a, b = min(i, j), max(i, j)
            sub = sub_groups(a, b, edges) if groups else sub_bipartite(a, b)
            raw = c.u[b] - c.u[a] if sub else c.u[b] + c.u[a]
            assert raw == linear(x)
            c.bound("raw", x.bit_count())
            c.emit(i, j, row, raw + (z if i > j or i == 255 else 0))
    return c.finish(unique, duplicates, 128)


def color(v):
    n = (v + int(v < 31)) & 7
    return n ^ (4 if n & 3 == 3 else 0)


def lowbit_index(mask):
    assert 0 < mask < 8
    return (mask & -mask).bit_length() - 1


def every_word(keep):
    edges, _ = bipartite()
    atoms = [3 << (2 * v) for v in range(63)]
    adj = [set() for _ in atoms]
    for q, (a, b) in enumerate(edges, 128):
        assert endpoints(q) == (a, b)
        assert color(a) ^ color(b) != 7
        adj[a].add(b)
        adj[b].add(a)
    assert all(len({color(w) for w in s}) == len(s) for s in adj)
    assert all(len(s & t) <= 1 for s, t in combinations(adj, 2))
    h = [sum(m for v, m in enumerate(atoms) if color(v) >> k & 1)
         for k in range(3)]
    assert all(m.bit_count() == 64 for m in h)
    assert all((a ^ b).bit_count() == 64 for a, b in combinations(h, 2))
    uh = [linear(m) for m in h]
    z = linear(Z)
    table = ([0] + SINGLES[:127] + [atoms[u] | atoms[v] for u, v in edges]
             + [FULL ^ Z])
    c = Check("all16", table)
    c.bound("H", 64)
    diag = crossing = 0
    for word in range(65536):
        i, j = divmod(word, 256)
        p, q = min(i, j), max(i, j)
        a, b = table[p], table[q]
        if p == q and 1 <= p <= 254:
            diag += 1
            if p <= 127:
                k = 0
                inside = p != 127 and (color((p - 1) // 2) & 1)
            else:
                u, v = endpoints(p)
                k = lowbit_index(7 ^ color(u) ^ color(v))
                inside = (color(u) >> k) & 1
            value = uh[k] - c.u[p] if inside else uh[k] + c.u[p]
            row = h[k] ^ a
        elif (128 <= p < q <= 254 and
              not set(endpoints(p)).isdisjoint(endpoints(q))):
            crossing += 1
            u, = set(endpoints(p)) - set(endpoints(q))
            v, = set(endpoints(q)) - set(endpoints(p))
            k = lowbit_index(color(u) ^ color(v))
            sign = -1 if (color(u) >> k) & 1 else 1
            diff = sign * (c.u[p] - c.u[q])
            assert (a & ~b).bit_count() == (b & ~a).bit_count() == 2
            c.bound("diff", 2, 2)
            value = uh[k] + diff
            row = h[k] ^ a ^ b
        else:
            value = (c.u[q] - c.u[p] if sub_bipartite(p, q)
                     else c.u[q] + c.u[p])
            row = a ^ b
        assert value == linear(row)
        c.bound("raw", row.bit_count())
        use_z = i > j or i == 255
        c.emit(i, j, row | (Z if use_z else 0), value + (z if use_z else 0))
    assert (diag, crossing) == (254, 772)
    c.finish(65536, 0, 128, keep)


def triangle_color(x):
    if 3 <= x <= 5:
        return 6 - x
    return x % 3


def triangle_edge(q):
    assert 128 <= q <= 255
    if q >= 254:
        return 3 * (q - 254), 126
    t, r = divmod(q - 128, 3)
    return 3 * t + int(r == 2), 3 * t + 1 + int(r != 0)


def physical_order():
    order = [0]
    for t in range(42):
        p = 1 + 3 * t
        e = 128 + 3 * t
        if t < 2:
            block = [e + 2, p + 1, e, e + 1, p + 2, 254 + t, p]
            order.extend(block if t == 0 else [127] + block[::-1])
        else:
            order.extend([p, e + 2, e, e + 1, p + 1, p + 2])
    assert sorted(order) == list(range(256))
    return order


def low_every_word(keep):
    table = graph_table(True)
    for q in range(128, 256):
        u, v = triangle_edge(q)
        assert table[q] == (1 << u) | (1 << v)
    h = [sum(1 << x for x in range(127) if triangle_color(x) >> k & 1)
         for k in (0, 1)]
    h.extend(((1 << 63) - 1) << s for s in (63, 30))
    assert [m.bit_count() for m in h] == [43, 43, 63, 63]
    assert sorted((a ^ b).bit_count() for a, b in combinations(h, 2)) == [
        64, 64, 64, 64, 66, 84]
    uh = [linear(m) for m in h]
    z = linear(Z)
    c = Check("sum-all16", table)
    for m in h:
        c.bound("H", m.bit_count())
    stats = [0] * 6
    order = physical_order()
    quick = 0
    for word in range(65536):
        i, j = divmod(word, 256)
        p, q = sorted((order[i], order[j]))
        k = None
        kind = 0
        if p == q:
            if p in (0, 255):
                row = value = 0
            else:
                kind, k = 5, 3
                row, value = table[p], c.u[p]
        else:
            row = table[p] ^ table[q]
            value = c.u[p] + c.u[q]
            if p == 0 and q >= 128:
                kind, k = 1, 2
            elif 1 <= p < 128 <= q:
                x = p - 1
                a, b = triangle_edge(q)
                if x in (a, b):
                    kind = 2
                    y = a + b - x
                    value = c.u[q] - c.u[p]
                    k = (2 if x == 126 else x // 3 if y == 126
                         else (x - y) % 3 - 1)
                    assert 0 <= k < 3
                elif q < 254 and x // 3 == a // 3 and x % 3:
                    kind, k = 3, 1 + x % 3
                elif q >= 254 and (x // 3 == a // 3 or (q == 254 and x == 3)):
                    kind, k = 3, 2
            elif 128 <= p < q:
                left, right = set(triangle_edge(p)), set(triangle_edge(q))
                if left & right:
                    kind = 4
                    u, = left - right
                    v, = right - left
                    k = lowbit_index(triangle_color(u) ^ triangle_color(v))
                    sign = -1 if (triangle_color(u) >> k) & 1 else 1
                    value = sign * (c.u[p] - c.u[q])
                    c.bound("diff", 1, 1)
        stats[kind] += 1
        if kind != 4:
            assert value == linear(row)
            c.bound("input", row.bit_count())
        if k is not None:
            if kind != 4:
                assert (row & h[k]) in (0, row)
                if row & h[k]:
                    value = -value
            value = uh[k] + value
            row ^= h[k]
        assert value == linear(row)
        c.bound("raw", row.bit_count())
        use_z = i > j or p == q == 255
        if min(i, j) > 0 and abs(i - j) > 4:
            quick += 1
            assert kind == 0 and value == c.u[order[i]] + c.u[order[j]]
            assert use_z == (i > j)
        c.emit(i, j, row | (Z if use_z else 0), value + (z if use_z else 0))
    assert stats == [64074, 256, 512, 178, 262, 254], stats
    assert quick == 62750, quick
    c.finish(65536, 0, 67, keep)


if __name__ == "__main__":
    base = ordinary()
    signed("signed", four_groups(False), 32293, 0)
    center(base)
    graph_z = add_z(base)
    zbase = signed("signed+Z", bipartite(), 64510, 0)
    signed("groups+Z", four_groups(True), 64570, 14)
    every_word(zbase)
    low_every_word(graph_z)
