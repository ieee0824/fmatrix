"""MIXED.md の全対判定を、全ての赤集合の検査と照合する。Python 3.10 以上。"""

from itertools import combinations


def bits(mask):
    while mask:
        bit = mask & -mask
        yield bit.bit_length() - 1
        mask -= bit


def graph(n, edges):
    adj = [0] * n
    for a, b in edges:
        adj[a] |= 1 << b
        adj[b] |= 1 << a
    return adj


def common(adj):
    """直径2以下で三角形があれば、全三角形の共通部分を返す。"""
    full = (1 << len(adj)) - 1
    common_tri = full
    found = False
    for i, nb in enumerate(adj):
        covered = (1 << i) | nb
        for j in bits(nb):
            covered |= adj[j]
            if j <= i:
                continue
            third = nb & adj[j]
            if third:
                found = True
                pair = (1 << i) | (1 << j)
                common_tri &= pair | (third if third.bit_count() == 1 else 0)
        if covered != full:
            return None
    return common_tri if found else None


def path_exception(adj):
    if len(adj) < 8:
        return 0
    centers = [i for i, row in enumerate(adj) if row.bit_count() == len(adj) - 1]
    if len(centers) != 1:
        return 0
    leaves = [i for i in range(len(adj)) if i != centers[0]]
    ds = [adj[i].bit_count() - 1 for i in leaves]
    if sorted(d for d in ds if d) != [1, 1, 2, 2]:
        return 0
    return sum(1 << i for i, d in zip(leaves, ds) if d == 2)


def fast(adj, common_tri):
    n = len(adj)
    full = (1 << n) - 1
    partners = None
    for size in ((2, 3) if common_tri else (2,)):
        for group in combinations(range(n), size):
            mask = sum(1 << i for i in group)
            nb = mask
            deg = 0
            for i in group:
                nb |= adj[i]
                deg += adj[i].bit_count()
            if size + nb.bit_count() > n + 1:
                continue
            d = deg - size - nb.bit_count() + 2
            if d <= 0:
                continue
            if d > 2:
                return set()
            if partners is None:
                partners = {i: full ^ (1 << i) for i in group}
            for i in partners:
                need = d - ((mask >> i) & 1)
                if need:
                    partners[i] &= mask if need == 1 else 0

    if partners is None:
        candidates = ((1 << i) | (1 << j) for i, j in combinations(range(n), 2))
    else:
        candidates = ((1 << i) | (1 << j) for i, m in partners.items() for j in bits(m))
    forbidden = path_exception(adj)
    return {p for p in candidates if p & ~common_tri and p != forbidden}


def exhaustive(adj, common_tri):
    """対ごとに葉を割り当て、TRIANGLE §1.1 の式を全ての部分集合で調べる。"""
    n = len(adj)
    closed = [0] * (1 << n)
    total_deg = [0] * (1 << n)
    for m in range(1, 1 << n):
        rem = m & (m - 1)
        bit = m ^ rem
        row = adj[bit.bit_length() - 1]
        closed[m] = closed[rem] | row | bit
        total_deg[m] = total_deg[rem] + row.bit_count()
    answer = set()
    for i, j in combinations(range(n), 2):
        p = (1 << i) | (1 << j)
        if not p & ~common_tri:
            continue
        for m in range(1, 1 << n):
            s = total_deg[m] - (m & p).bit_count()
            if min(n, s) > m.bit_count() + closed[m].bit_count() - 2:
                break
        else:
            answer.add(p)
    return answer


def cases():
    # 6点まではラベル付きグラフの全て。
    for n in range(3, 7):
        pairs = list(combinations(range(n), 2))
        for m in range(1 << len(pairs)):
            yield graph(n, (pairs[i] for i in bits(m)))
    # 中心0、通常の端1..p、不足候補 p+1,p+2。
    # 各近傍の大きさと交差数だけを動かす。同型を除く必要はない。
    for p in range(4, 8):
        u, v = p + 1, p + 2
        for a in range(1, p + 1):
            for b in range(a + 1):
                for overlap in range(max(0, a + b - p), b + 1):
                    for joined in (False, True):
                        edges = [(0, i) for i in range(1, p + 3)]
                        edges += [(u, j) for j in range(1, a + 1)]
                        edges += [(v, j) for j in range(a - overlap + 1, a - overlap + b + 1)]
                        if joined:
                            edges.append((u, v))
                        yield graph(p + 3, edges)


def main():
    tested = empty = exceptions = 0
    for adj in cases():
        j = common(adj)
        if j is None:
            continue
        got = fast(adj, j)
        want = exhaustive(adj, j)
        assert got == want, (adj, j, got ^ want)
        tested += 1
        empty += j == 0
        exceptions += bool(path_exception(adj))
    assert exceptions and empty
    print("ok graphs", tested, "no common vertex", empty, "exceptional path", exceptions)


if __name__ == "__main__":
    main()
