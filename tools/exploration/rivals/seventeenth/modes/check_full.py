"""FULL.md の小規模検査。標準ライブラリのみ。引数なしなら 3..6 頂点。"""
from itertools import combinations
import sys


def shapes(last):
    # 端点に葉を 1 点追加し、各頂点を根とした括弧列の最小値で同型を除く。
    def word(tree, v, parent):
        children = sorted(word(tree, w, v) for w in tree[v] if w != parent)
        return "(" + "".join(children) + ")"

    rep = {None: [()]}
    for n in range(2, last + 1):
        nxt = {}
        for tree in rep.values():
            for v in range(n - 1):
                a = tree[:] + [(v,)]
                a[v] = a[v] + (n - 1,)
                key = min(word(a, i, -1) for i in range(n))
                nxt[key] = a
        rep = nxt
        if n >= 3:
            yield n, list(nxt.values())


def instance(tree):
    n = len(tree)
    all_cols = (1 << n) - 1
    root = next(i for i, adj in enumerate(tree) if len(adj) == 1)
    order, parent = [root], {root: -1}
    for v in order:
        for w in tree[v]:
            if w != parent[v]:
                order.append(w)
                parent[w] = v
    sub = {v: 1 << v for v in order}
    for v in order[:0:-1]:
        sub[parent[v]] |= sub[v]
    cuts = [sub[v] for v in order[1:]]
    # 各辺の符号は行の親と子のビットから直接得る。
    pairs = []
    for i, j in combinations(range(n - 1), 2):
        for h in (0, 1):
            y = (all_cols * h) ^ cuts[i] ^ cuts[j]
            ids = []
            for t, v in enumerate(order[1:]):
                p, c = (y >> parent[v]) & 1, (y >> v) & 1
                if p != c:
                    ids.append(2 * t + p)
            assert len(ids) == 2
            pairs.append((ids[0], ids[1], h, y))
    return order, parent, cuts, pairs


def partitions(d, budget):
    # 各 ID の d 回の出現を非空の部分へ分割。使用順に 0,1,... とする。
    def extend(a, high):
        if len(a) == d:
            yield high, a
            return
        for v in range(min(high + 1, budget) + 1):
            yield from extend(a + (v,), max(high, v))
    yield from extend((0,), 0)


def feasibility(adj):
    # 根の係数のみの緩和。Y_u+Y_v=2h の全解を各連結成分で求める。
    # 通常加算では Y_u=2T_u+J の全頂点が同じ偶奇である必要がある。
    offset = [0] * len(adj)
    sign = [0] * len(adj)
    parity = set()
    for start in range(len(adj)):
        if sign[start]:
            continue
        sign[start] = 1
        todo, z = [start], None
        for u in todo:
            for v, h in adj[u]:
                v0 = 2 * h - offset[u]
                if not sign[v]:
                    sign[v], offset[v] = -sign[u], v0
                    todo.append(v)
                elif sign[v] == -sign[u]:
                    if offset[v] != v0:
                        return False, False, False
                else:
                    val = sign[u] * ((v0 - offset[v]) // 2)
                    if z is not None and z != val:
                        return False, False, False
                    z = val
        if z is not None:
            parity.add(z % 2)
    # 両方の L_h が奇数座標を持つ場合、奇閉歩そのものが不可能。
    return len(parity) <= 1, True, not parity


def fewer_roles(N, leaves, pairs, fixed_diameter=None):
    # 構成を知らない探索。各 ID の各出現を好きな複製へ割り当てる。
    limit = N - 3 if fixed_diameter is None else 2 * N - fixed_diameter - 3
    if limit < 0:
        return 0
    choices = list(partitions(N - 1, limit))
    slots = []
    count = 0

    def visit(used):
        nonlocal count
        if len(slots) < 2 * N:
            base = len(slots) + used
            for extra, a in choices:
                if used + extra <= limit:
                    slots.append(tuple(base + i for i in a))
                    visit(used + extra)
                    slots.pop()
            return
        count += 1
        it = [iter(a) for a in slots]
        adj = [[] for _ in range(2 * N + used)]
        for i, j, h, _ in pairs:
            u, v = next(it[i]), next(it[j])
            adj[u].append((v, h))
            adj[v].append((u, h))
        direct, double, mixed = feasibility(adj)
        if fixed_diameter is not None:
            assert not mixed, (N, leaves, slots, "fixed common term")
            return
        assert not direct, (N, leaves, slots, "ordinary")
        assert not double or used >= min(N - 2, 2 * (N - leaves)), (
            N, leaves, slots, "scaled")

    visit(0)
    return count


def layout(n, cuts, pairs, leaves):
    # 一方の外側色だけで、同時使用する組から独立集合を全て算出する。
    full = (1 << n) - 1
    p = n - 1 - leaves
    sides = set()
    edges = set()
    for u, v, _, _ in pairs:
        x, y = cuts[u // 2], cuts[v // 2]
        if x & y:
            x ^= full
        sides.update((x, y))
        edges.add((x, y))
    assert len(sides) == n - 1 + p
    ix = {x: 1 << i for i, x in enumerate(sorted(sides))}
    edges = [ix[x] | ix[y] for x, y in edges]
    indep = [s for s in range(1 << len(sides))
             if not any((s & e) == e for e in edges)]
    best = max((a | b).bit_count() for a in indep for b in indep)
    diam, a, b = max((sum(((x >> i) ^ (x >> j)) & 1 for x in cuts), i, j)
                     for i, j in combinations(range(n), 2))
    assert best == p + diam
    left = sum(ix[x] for x in sides if x >> a & 1)
    right = sum(ix[x] for x in sides if x >> b & 1 and not (x >> a & 1))
    assert left in indep and right in indep and (left | right).bit_count() == best
    return sides


def witness(n, cuts, pairs):
    # 全 2 切断に、各単切断の両色を各 2 回と空切断の両色を各 3 回追加。
    full = (1 << n) - 1
    rows = [y for _, _, _, y in pairs]
    rows += [z for x in cuts for z in (x, x ^ full)] * 2 + [0, full] * 3
    for u, v in combinations(range(n), 2):
        d = sum(((y >> u) ^ (y >> v)) & 1 for y in rows)
        t = sum(((x >> u) ^ (x >> v)) & 1 for x in cuts)
        assert d == 2 * t * (n + 1 - t)
        if t == 1:
            assert d < len(rows) - d
        else:
            assert min(d, len(rows) - d) > 2 * n


def symbolic(tree, data, sides, q):
    order, parent, cuts, pairs = data
    n, N, last = len(tree), len(tree) - 1, len(tree) - 2
    full = (1 << n) - 1

    def bits(mask):
        return tuple(mask >> i & 1 for i in range(n))

    def add(x, y):
        return tuple(a + b for a, b in zip(x, y))

    def neg(x):
        return tuple(-a for a in x)

    def lin(mask):
        return tuple(a * (1 - 2 * b) for a, b in zip(bits(mask), bits(q)))

    K = [bits(q), bits(q ^ full)]
    val = {v: lin(1 << v) for v in order}
    cost = 0
    for v in order[:0:-1]:
        val[parent[v]] = add(val[parent[v]], val[v])
        cost += 1
    delta = val[order[0]]
    assert delta == lin(full)
    P = [val[v] for v in order[1:]]
    assert P == list(map(lin, cuts))
    M = {i: neg(P[i]) for i in range(1, N)}
    C = {0: lin(1 << order[0])}
    for i in range(1, last):
        C[i] = add(delta, neg(P[i]))
        cost += 1
    assert cost == 2 * N - 2
    zero = bits(0)
    left = set(P[:-1] + list(C.values()) + [zero, delta])
    right = set(P[1:] + list(M.values()) + [zero])
    assert (len(left), len(right), len(left | right)) == (2 * N, 2 * N - 1, 3 * N)

    def check(x, y, mask):
        assert x in left and y in right
        assert add(K[0], add(x, y)) == bits(mask ^ q)

    check(zero, zero, 0)
    check(delta, zero, full)
    for i, x in enumerate(cuts):
        if i == last:
            check(zero, P[i], x)
            check(delta, M[i], x ^ full)
        else:
            check(P[i], zero, x)
            check(C[i], zero, x ^ full)

    values = {}
    for x in sides:
        t = lin(x)
        values[x, 0] = add(K[0], add(t, t))
        values[x, 1] = add(K[1], neg(add(t, t)))
    assert len(set(values.values())) == 2 * len(sides)
    for u, v, h, y in pairs:
        i, j = u // 2, v // 2
        check(C[i] if h else P[i], M[j] if v & 1 else P[j], y)
        x, z = cuts[i], cuts[j]
        if x & z:
            x ^= full
        assert not (x & z)
        m = 1 if (x | z) != y else 0
        ans = bits(q ^ y)
        assert add(values[x, m], values[z, m]) == add(ans, ans)


def no_common(n, cuts, q):
    # 最長道の両端を使って根を変更。番号は元の順に依存させない。
    full = (1 << n) - 1
    d, a, b = max((sum(((s >> i) ^ (s >> j)) & 1 for s in cuts), i, j)
                  for i, j in combinations(range(n), 2))
    sub = [x ^ full if x >> a & 1 else x for x in cuts]
    first = full ^ (1 << a)
    last = 1 << b
    path = {x for x in sub if x >> b & 1}
    off = set(sub) - path

    def bits(mask):
        return tuple(mask >> i & 1 for i in range(n))

    def add(x, y, sign=1):
        return tuple(v + sign * w for v, w in zip(x, y))

    zero, K, other = bits(0), bits(q), bits(q ^ full)
    delta = add(other, K, -1)
    A = {x: add(bits(q ^ x), K, -1) for x in sub}
    B = {x: add(K, A[x]) for x in off}
    C = {x: add(K, A[x], -1) for x in sub if x != first}
    E = {x: add(other if x in path else delta, A[x], -1)
         for x in sub if x != last}
    left = list(A.values()) + [E[x] for x in off] + [zero, delta]
    right = list(B.values()) + list(C.values()) + [E[x] for x in path if x != last] + [K]
    assert (len(left), len(right)) == (2 * (n - 1) - d + 2, 2 * (n - 1) - 1)
    assert all(-1 <= v <= 2 for z in left + right for v in z)

    def check(x, y, m):
        assert x in left and y in right
        assert add(x, y) == bits(q ^ m)

    check(zero, K, 0)
    check(delta, K, full)
    for x in sub:
        check(A[x], K, x)
        if x == last:
            check(delta, C[x], x ^ full)
        elif x in path:
            check(zero, E[x], x ^ full)
        else:
            check(E[x], K, x ^ full)
    for x, y in combinations(sub, 2):
        if x & y:
            if x & y == x:
                x, y = y, x
            check(A[x], C[y], x ^ y)
            if x in path:
                check(A[y], E[x], full ^ x ^ y)
            else:
                check(E[x], B[y], full ^ x ^ y)
        else:
            if y in path:
                x, y = y, x
            check(A[x], B[y], x ^ y)
            check(E[y], C[x], full ^ x ^ y)


def main(last, fixed=False):
    for n, trees in shapes(last):
        count = 0
        for tree in trees:
            data = instance(tree)
            _, _, cuts, pairs = data
            leaves = sum(len(adj) == 1 for adj in tree)
            if fixed:
                diam = max(sum(((s >> i) ^ (s >> j)) & 1 for s in cuts)
                           for i, j in combinations(range(n), 2))
                count += fewer_roles(n - 1, leaves, pairs, diam)
                continue
            witness(n, cuts, pairs)
            count += fewer_roles(n - 1, leaves, pairs)
            sides = layout(n, cuts, pairs, leaves)
            for q in range(1 << n):
                symbolic(tree, data, sides, q)
                no_common(n, cuts, q)
        if fixed:
            print("fixed n", n, "trees", len(trees), "partitions", count, "OK")
        else:
            print("n", n, "trees", len(trees), "partitions", count,
                  "orientations", len(trees) * (1 << n), "OK")


if __name__ == "__main__":
    if sys.argv[1:] == ["--fixed"]:
        main(5, True)
    else:
        main(int(sys.argv[1]) if len(sys.argv) > 1 else 6)
