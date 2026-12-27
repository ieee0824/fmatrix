"""未知順の隣接対を閉近傍で回収。3窓の直接参照、全列・全支持の検査を行う。"""
from random import Random
from itertools import combinations, product


def recover(s, m):
    nb = [tuple(j for j, t in enumerate(s)
                if i == j or m*(u & t).bit_count() != u.bit_count()*t.bit_count())
          for i, u in enumerate(s)]
    quotient = {}
    for j, key in enumerate(nb):
        quotient.setdefault(key, []).append(j)
    groups = list(quotient.values())
    assert all(len(g) == 4 for g in groups)
    adj = [[j for j, t in enumerate(groups) if i != j and t[0] in nb[g[0]]]
           for i, g in enumerate(groups)]
    assert sorted(map(len, adj)) == [1, 1]+[2]*(len(groups)-2)
    order = [next(i for i, x in enumerate(adj) if len(x) == 1)]
    while len(order) < len(groups):
        nxt, = [j for j in adj[order[-1]] if j not in order]
        order.append(nxt)
    groups = [groups[i] for i in order]
    left, right = {}, {}
    for a, b in zip(groups, groups[1:]):
        view = {i: tuple(j for j in b if s[i] & s[j]) for i in a}
        choices = sorted(set(view.values()))
        assert len(choices) == 2 and all(len(c) == 2 for c in choices)
        assert set(choices[0]).isdisjoint(choices[1])
        for i in a:
            right[i] = choices.index(view[i])
        for v, cols in enumerate(choices):
            for j in cols:
                left[j] = v
    for v in (0, 1):
        for a, j in enumerate(i for i in groups[0] if right[i] == v):
            left[j] = a
        for b, j in enumerate(i for i in groups[-1] if left[i] == v):
            right[j] = b
    out = []
    for g in groups:
        by_label = {left[j] + 2*right[j]: j for j in g}
        out.append([by_label[x] for x in range(4)])
    return out


def codebook(columns, B):
    h = len(columns)
    res = [None]*(1 << (h+1))
    res[:4] = [B[j] for j in columns[0]]
    for j in range(1, h):
        off = 1 << (j+1)
        for x in range(off):
            old, bit = res[x], (x >> j) & 1
            for c in (1, 0):
                v = B[columns[j][bit+2*c]]
                res[x + c*off] = tuple(a+b for a, b in zip(old, v))
    return res


def check(h):
    d = h*3
    k = d*4
    m = 1 << (d+1)
    rand = Random(112+h)
    perm = list(range(k))
    rand.shuffle(perm)
    rows = [tuple(perm[4*i+((x >> i) & 3)] for i in range(d)) for x in range(m)]
    rand.shuffle(rows)
    s = [0]*k
    for t, row in enumerate(rows):
        for j in row:
            s[j] |= 1 << t
    mapping = recover(s, m)
    B = [tuple(rand.randrange(-128, 128) for _ in range(4)) for _ in range(k)]
    tables = [codebook(mapping[h*j:h*(j+1)], B) for j in range(3)]
    seen = set()
    for t, row in enumerate(rows):
        w = 0
        for i, g in enumerate(mapping):
            q, = [v for v, col in enumerate(g) if (s[col] >> t) & 1]
            if i:
                assert ((w >> i) & 1) == (q & 1)
            w |= q << i
        assert {g[(w >> i) & 3] for i, g in enumerate(mapping)} == set(row)
        seen.add(w)
        for lane in range(4):
            actual = sum(tab[(w >> (j*h)) & (len(tab)-1)][lane] for j, tab in enumerate(tables))
            assert actual == sum(B[col][lane] for col in row)
    assert len(seen) == m
    print("h", h, "rows", m, "packed bits", d+1, "observed", sum(map(len, tables)),
          "cartesian", 3*4**h)
    if h == 1:
        # 12列の全部分集合の射影件数と、3色の全列割当ての下限を別に検査する。
        masks = [sum(1 << j for j in row) for row in rows]
        size = [len({row & q for row in masks}) for q in range(1 << k)]
        for q, n in enumerate(size):
            if q.bit_count() >= 2:
                assert n**4 >= 16 << q.bit_count()
        total = (1 << k)-1
        best = 3*m
        for a in range(1 << k):
            other = total ^ a
            b = other
            while True:
                best = min(best, size[a]+size[b]+size[other ^ b])
                if b == 0:
                    break
                b = (b-1) & other
        assert best == 12
        print("all allocations", 3**k, "best", best)


if __name__ == "__main__":
    for h in (1, 2, 3, 4):
        check(h)
