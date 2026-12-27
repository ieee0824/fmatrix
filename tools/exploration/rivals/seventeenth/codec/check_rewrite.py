"""Small, self-contained coefficient checks for REWRITE.md. No input files."""

from collections import Counter, defaultdict
from fractions import Fraction
from itertools import combinations, product
from math import ceil, floor


def design(name):
    """Return a tree, one cut pair and root bit per row, and column multiplicities."""
    single = name.startswith("single")
    boundary = name.endswith("boundary")
    p = ["p" + str(i) for i in range(6 if single else 4)]
    n = ["n" + str(i) for i in range(12 if single and boundary else len(p))]
    parent = {v: "r" for v in p + n}
    edges = []

    def group(vs, h):
        pairs = product(vs[:3], vs[3:]) if single else combinations(vs, 2)
        edges.extend((i, j, h) for i, j in pairs)

    group(p, 0)
    group(n[:len(p)], 1)
    alpha = Counter()
    if name == "single-ok":
        alpha["r"] = 4
        for i in range(3, 6):
            alpha[p[i]], alpha[n[i]] = 1, -3
    elif name == "double-only":
        alpha["r"] = 2
        for i in n:
            alpha[i] = -1
    elif name == "double-boundary":
        alpha["r"] = alpha[p[0]] = 1
        for i in n:
            alpha[i] = -1
        parent[n[0]] = p[0]
        edges.append((p[0], n[0], 0))
    elif name == "single-boundary":
        group(n[6:], 1)
        alpha["r"] = 10
        for i in (3, 4, 5, 9, 10, 11):
            alpha[n[i]] = -2
        parent[n[0]] = p[0]
        parent[n[6]] = p[3]
        edges += [(p[0], n[0], 0), (p[3], n[6], 0), (n[0], n[6], 1)]
    else:
        raise ValueError(name)
    assert sum(alpha.values()) == -2
    return p, n, parent, edges, alpha


def fixture(name):
    p, n, parent, edges, alpha = design(name)
    vs = ["r"] + p + n
    m = len(edges)
    # Edges of the small tree are identified by their child vertices.
    paths = {"r": set()}
    for v in p + n:
        paths[v] = paths[parent[v]] | {v}
    degree = Counter(v for a, b, _ in edges for v in (a, b))
    assert all(0 < 2 * degree[v] < m for v in p + n)
    for a, b in combinations(vs, 2):
        path = paths[a] ^ paths[b]
        if len(path) > 1:
            crossings = sum((i in path) != (j in path) for i, j, _ in edges)
            # Every non-tree edge is strictly more expensive than its tree path.
            assert min(crossings, m-crossings) > max(degree[i] for i in path)
    cols = []
    for v in vs:
        if alpha[v] == 0:
            cols += [(v, 0), (v, 1)]
        else:
            cols += [(v, int(alpha[v] < 0))] * abs(alpha[v])
    assert len(cols) <= 128 and len(cols) % 2 == 0
    cols += [("r", 0), ("r", 1)] * ((128-len(cols)) // 2)
    assert len(cols) == 128 and cols[0] == ("r", 0)
    assert sum(f for _, f in cols) == 65
    rows = []
    for i, j, h in edges:
        y = {"r": h}
        for v in p + n:
            y[v] = y[parent[v]] ^ int(v in (i, j))
            if v in (i, j):
                assert y[parent[v]] == int(v in n)
        rows.append(tuple(y[v] ^ f for v, f in cols))
    assert len(set(rows)) == len(rows)
    assert all(set(col) == {0, 1} for col in zip(*rows))
    return rows, cols, parent


def prim(rows, cols, parent):
    """Use original column 0 and retain the first parent on a tie."""
    m = len(rows)
    bits = [sum(v << i for i, v in enumerate(col)) for col in zip(*rows)]
    tree = [(0, 0, 0)]
    todo = {i: (m+1, 0, 0) for i in range(1, 128)}
    while todo:
        u, _, q = tree[-1]
        for v in todo:
            distance = (bits[u] ^ bits[v]).bit_count()
            cost = min(distance, m-distance)
            if cost < todo[v][0]:
                todo[v] = (cost, len(tree)-1, q ^ int(2*distance > m))
        v = min(todo, key=lambda z: (todo[z][0], z))
        _, j, flip = todo.pop(v)
        tree.append((v, j, flip))
    seen = set()
    for v, j, q in tree:
        assert q == cols[v][1]
        a, b = cols[tree[j][0]][0], cols[v][0]
        if a != b:
            assert b not in seen and parent[b] == a
            seen.add(b)
    assert seen == set(parent)
    return tree


def add(a, b):
    return tuple(x+y for x, y in zip(a, b, strict=True))


def mul(c, a):
    return tuple(c*x for x in a)


def recover(rows, tree):
    """Propagate all 128 symbolic coefficients in the original column order."""
    q = [0] * 128
    sub = []
    for v, _, flip in tree:
        q[v] = flip
        t = [0] * 128
        t[v] = 1-2*flip
        sub.append(tuple(t))
    w = {}
    for i in range(127, 0, -1):
        w[i], w[128+i] = sub[i], mul(-1, sub[i])
        p = tree[i][1]
        sub[p] = add(sub[p], sub[i])
    k = [tuple(q), tuple(1-x for x in q)]
    assert sum(q) == 65 and sub[0] == add(k[1], mul(-1, k[0]))
    pairs = []
    for row in rows:
        y = [row[v] ^ flip for v, _, flip in tree]
        i, j = [v + 128*y[p] for v, (_, p, _) in enumerate(tree) if y[v] != y[p]]
        assert add(k[y[0]], add(w[i], w[j])) == row
        pairs.append((i, j, y[0]))
    return k, sub[0], w, pairs


def propagate(pairs):
    """Solve d_i+d_j=2h by independent graph propagation; test bipartiteness too."""
    adj = defaultdict(list)
    for i, j, h in pairs:
        adj[i].append((j, h))
        adj[j].append((i, h))
    bipartite, ok = True, True
    form, result = {}, {}
    for root in adj:
        if root in form:
            continue
        form[root] = (1, 0)
        queue, fixed = [root], set()
        for i in queue:
            s, c = form[i]
            for j, h in adj[i]:
                if j not in form:
                    form[j] = (-s, 2*h-c)
                    queue.append(j)
                t, d = form[j]
                if s+t == 0:
                    if c+d != 2*h:
                        ok = False
                else:
                    bipartite = False
                    assert (2*h-c-d) % (s+t) == 0
                    fixed.add((2*h-c-d) // (s+t))
        if len(fixed) > 1:
            ok = False
        z = min(fixed, default=0)
        for i in queue:
            s, c = form[i]
            result[i] = s*z+c
    if ok:
        assert all(result[i]+result[j] == 2*h for i, j, h in pairs)
    return bipartite, ok


def colors(pairs, deleted=()):
    adj = defaultdict(list)
    for i, j, _ in pairs:
        if i not in deleted and j not in deleted:
            adj[i].append(j)
            adj[j].append(i)
    side = {}
    for root in {v for i, j, _ in pairs for v in (i, j)} - set(deleted):
        if root in side:
            continue
        queue = [root]
        side[root] = 0
        for i in queue:
            for j in adj[i]:
                if j not in side:
                    queue.append(j)
                    side[j] = 1-side[i]
                if side[i] == side[j]:
                    return None
    return side


def split_check(rows, pairs, doubled):
    # This fixture has two K4 components with nonzero parities.
    assert len(doubled) == 8
    assert all(any(z % 2 for z in word) for word in doubled.values())
    for n in range(5):
        for deleted in combinations(sorted(doubled), n):
            side = colors(pairs, deleted)
            if side is None:
                continue
            assert n == 4
            # Halve coefficients, not the numerical dot products.
            tab = {(i, s): tuple((z+s)//2 for z in word)
                   for i, word in doubled.items() for s in (0, 1)
                   if i in deleted or side[i] == s}
            assert len(tab) == 12
            for row, (i, j, _) in zip(rows, pairs, strict=True):
                si = side.get(i, 1-side.get(j, 1))
                sj = side.get(j, 1-si)
                assert si != sj
                assert add(tab[i, si], tab[j, sj]) == row
            return n
    raise AssertionError("no transversal of size four")


def repair_check(rows, pairs, tab, scale, delta, expected_shift):
    # Copy only the first endpoint of the exceptional edge, keeping all originals.
    copies = {}
    for row, (i, j, _) in zip(rows, pairs, strict=True):
        target = mul(scale, row)
        a, b = tab[i], tab[j]
        if add(a, b) != target:
            a = add(a, mul(expected_shift, delta))
            copies[i] = a
        assert add(a, b) == target
    assert len(copies) == 1
    return len(copies)


def check(name, expected_m, target, error, bipartite, double):
    rows, cols, parent = fixture(name)
    assert len(rows) == expected_m
    tree = prim(rows, cols, parent)
    k, delta, w, pairs = recover(rows, tree)
    assert len({v for i, j, _ in pairs for v in (i, j)}) == len(parent)
    assert sorted(sum(r)-target for r in rows) == sorted([0]*(expected_m-1)+[error])
    assert propagate(pairs) == (bipartite, double)
    # Both K_0 and K_1 are nonzero with disjoint supports. A single-scale
    # solution exists iff the doubled equations hold and the graph is bipartite.
    assert sum(k[0]) == 65 and sum(k[1]) == 63
    d = sum(delta)
    assert d == -2
    active = {v for i, j, _ in pairs for v in (i, j)}
    ts = {v: Fraction(target-sum(k[0])-2*sum(w[v]), 2*d) for v in active}
    doubled = {v: add(add(mul(2, w[v]), k[0]), mul(round(2*ts[v]), delta))
               for v in active}
    extra = 0
    if double:
        for row, (i, j, _) in zip(rows, pairs, strict=True):
            assert add(doubled[i], doubled[j]) == mul(2, row)
        if not bipartite:
            extra = split_check(rows, pairs, doubled)
    else:
        extra = repair_check(rows, pairs, doubled, 2, delta, 2 if bipartite else -1)
    if bipartite:
        sides = colors(pairs)
        assert sides is not None
        single = {}
        for v in active:
            side = sum(w[v]) % 2 if double else sides[v]
            a = ceil(ts[v]) if side else floor(ts[v])
            single[v] = add(add(w[v], mul(side, k[0])), mul(a, delta))
        if double:
            for row, (i, j, _) in zip(rows, pairs, strict=True):
                assert add(single[i], single[j]) == row
        else:
            assert repair_check(rows, pairs, single, 1, delta, 1) == extra
    print(name, "m", len(rows), "weight", dict(Counter(map(sum, rows))),
          "active", len(active), "bipartite", bipartite, "double", double,
          "single", bipartite and double, "extra", extra)


if __name__ == "__main__":
    check("single-ok", 18, 66, 0, True, True)
    check("double-only", 12, 65, 0, False, True)
    check("single-boundary", 30, 65, -2, True, False)
    check("double-boundary", 13, 65, 1, False, False)
