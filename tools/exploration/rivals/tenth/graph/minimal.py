"""包含極小な7色の異色型を、6色の型とリンクの極小横断集合から列挙する。

既定は13型だけ。--size 14 などの個別指定、--size all の全サイズ指定に対応。
--base 7 などで6色部分のサイズを限定できる。--list で各同型代表も出力する。
標準ライブラリのみ。classify13.py の4形分類は使わない。
"""
from argparse import ArgumentParser
from collections import Counter, defaultdict
from itertools import combinations, permutations, product
from math import factorial


V = tuple(range(6))
F = tuple(combinations(V, 3))
E = tuple(combinations(V, 2))
FB = {t: 1 << i for i, t in enumerate(F)}
EB = {e: 1 << i for i, e in enumerate(E)}
SMALL = FB[(0, 1, 2)] | FB[(3, 4, 5)]
QUADS = tuple(sum(FB[t] for t in combinations(q, 3)) for q in combinations(V, 4))
IN_TRIANGLE = tuple(sum(EB[e] for e in combinations(t, 2)) for t in F)
COMPS = tuple(FB[t] | FB[tuple(i for i in V if i not in t)] for t in F if 0 in t)
THIRD = tuple(tuple(FB[tuple(j for j in V if j not in e and j != i)]
                    if i not in e else 0 for e in E) for i in V)
AT_VERTEX = tuple(sum(EB[e] for e in E if i in e) for i in V)


def bits(x):
    while x:
        b = x & -x
        yield b.bit_length()-1
        x ^= b


def weight(x):
    return bin(x).count('1')


def symmetry(labels, code):
    return tuple(tuple(code[tuple(sorted(p[i] for i in group))] for group in labels)
                 for p in permutations(V))


def bases(k):
    # 相補2型を012と345に指定。画像にこの2型があるものだけ二重生成を防ぐ。
    face_maps = symmetry(F, FB)
    edge_maps = symmetry(E, EB)
    seen = set()
    rest = [b for b in FB.values() if not b & SMALL]
    for add in combinations(rest, k-2):
        h = SMALL | sum(add)
        if h in seen or any(not h & c for c in QUADS):
            continue
        included = list(bits(h))
        automorphisms = []
        for f, e in zip(face_maps, edge_maps):
            image = sum(f[i] for i in included)
            if image & SMALL == SMALL:
                seen.add(image)
            if image == h:
                automorphisms.append(e)
        yield h, automorphisms


def minimal_links(constraints, lo, hi):
    """最小包含制約から枝を分け、各辺の唯一の証人が失われたら戻る。"""
    req = []
    for c in sorted(set(constraints), key=lambda bitset: (weight(bitset), bitset)):
        if not c:
            return
        if not any(a & c == a for a in req):
            req.append(c)
    if len(req) < lo:
        return
    visited = set()
    def walk(g, n):
        if g in visited:
            return
        visited.add(g)
        unique = 0
        first = count = 0
        for c in req:
            hit = c & g
            if hit == 0:
                count += 1
                if not first:
                    first = c
            elif not hit & (hit-1):
                unique |= hit
        if unique != g or n+count < lo:
            return
        if not first:
            if n >= lo:
                yield g
            return
        if n < hi:
            for i in bits(first):
                yield from walk(g | (1 << i), n+1)
    yield from walk(0, 0)


def rooted(h, auto, lo, hi):
    # H内の固有証人を先に調べる。
    priv = 0
    for q in QUADS:
        mask = h & q
        if weight(mask) == 1:
            priv |= mask
    pairs = [pair for pair in COMPS if h & pair == pair]
    if len(pairs) == 1:
        priv |= pairs[0]
    deg = [sum(v in F[i] for i in bits(h)) for v in V]
    required = [sum(1 << i for i, t in enumerate(choices) if h & t) for choices in THIRD]
    edges = required+[IN_TRIANGLE[i] for i in range(20) if not h & (1 << i)]
    for g in minimal_links(edges, lo, hi):
        d = weight(g)
        if any(deg[i]+weight(g & AT_VERTEX[i]) > d for i in V):
            continue  # 6番色は最大次数で選ぶ
        # Hの型を消したときに失われる証人が全ての型にあるか。
        essential = priv
        for i in bits(h & ~priv):
            if not g & IN_TRIANGLE[i]:
                essential |= 1 << i
        if weight(h & ~essential) > 6:
            continue
        for i, opts in enumerate(required):
            hit = g & opts
            if hit and not hit & (hit-1):
                essential |= THIRD[i][hit.bit_length()-1]
        if essential != h:
            continue
        indices = list(bits(g))
        if any(sum(p[i] for i in indices) < g for p in auto):
            continue
        yield tuple(F[i] for i in bits(h))+tuple(E[j]+(6,) for j in indices)


def canonical(x):
    # 次数、相手の次数と共起型数の多重集合はいずれも色の入れ替えで不変。
    degree = [sum(i in t for t in x) for i in range(7)]
    pair = Counter(e for t in x for e in combinations(t, 2))
    blocks = defaultdict(list)
    for i in range(7):
        links = tuple(sorted((degree[j], pair[tuple(sorted((i, j)))])
                             for j in range(7) if i != j))
        blocks[degree[i], links].append(i)
    best = None
    relabels = []
    for parts in product(*(permutations(blocks[key]) for key in sorted(blocks))):
        order = sum(parts, ())
        inv = [0]*7
        for j, old in enumerate(order):
            inv[old] = j
        image = tuple(sorted(tuple(sorted(inv[i] for i in t)) for t in x))
        if best is None or image < best:
            best = image
            relabels = [order]
        elif image == best:
            relabels.append(order)
    root_orbits = []
    remaining = set(range(7))
    while remaining:
        old = relabels[0][min(remaining)]
        group = {p.index(old) for p in relabels}
        assert group <= remaining
        remaining -= group
        root_orbits.append(min(group))
    assert factorial(7) % len(relabels) == 0
    return best, tuple(root_orbits), len(relabels)


def verify(x):
    """分類に使ったリンクとは別に全4色、全6色を直接確認する。"""
    def complete(y):
        faces = [frozenset(t) for t in y]
        return (all(any(t <= q for t in faces)
                    for q in map(frozenset, combinations(range(7), 4)))
                and all(any(not a & b and i not in a | b for a, b in combinations(faces, 2))
                        for i in range(7)))
    assert complete(x)
    assert all(not complete(x[:i]+x[i+1:]) for i in range(len(x)))


def representatives(size=13, base=None):
    # k>=12 なら全6色で2対以上が完備するため、極小なら全m型が
    # 4色集合に対して不可欠。これは m<=20 と 4m>=7k を両立できない。
    for k in range(7, 12):
        if base is not None and k != base:
            continue
        lo = max((3*k+3)//4, (13 if size is None else size)-k)
        hi = min(15, (23 if size is None else size)-k)
        if lo > hi:
            continue
        # 同一の非標識型は最大次数を除いたとき常に同じkに来る。
        done = set()
        for h, auto in bases(k):
            for raw in rooted(h, auto, lo, hi):
                x, roots, aut = canonical(raw)
                if x in done:
                    continue
                done.add(x)
                verify(x)
                yield k, tuple(''.join(map(str, t)) for t in x), roots, aut


if __name__ == '__main__':
    parser = ArgumentParser()
    parser.add_argument('--size', default='13', choices=['all']+[str(i) for i in range(13, 24)])
    parser.add_argument('--base', type=int, choices=range(7, 12))
    parser.add_argument('--list', action='store_true')
    args = parser.parse_args()
    stats = defaultdict(lambda: [0, 0, 0])
    for k, x, roots, aut in representatives(None if args.size == 'all' else int(args.size), args.base):
        counts = stats[k, len(x)]
        counts[0] += 1
        counts[1] += len(roots)
        counts[2] += factorial(7)//aut
        if args.list:
            print(' '.join(x), '4点色候補', roots, 'Aut', aut)
    print('基部型数・全型数ごとの代表、4点色付き代表、名前付き総数')
    for key in sorted(stats):
        print(key, stats[key])
