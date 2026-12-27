"""射影で残る5配置を、各分割で左右を使い分ける必要条件で検査する。"""
from collections import Counter
from itertools import combinations
from math import comb
from check_projection import PALETTES, V, constraints, mask, max_missing, triples


def arc(i, j):
    return 128 + 7 * i + j


def clauses(D):
    # 各行は、どれか1組の左右が異なる必要がある。
    out = []
    for S in combinations(V, 6):
        s = mask(S)
        out.append([(t, s ^ t) for t in D if t & s == t and (s ^ t) in D and t < (s ^ t)])
    for S in combinations(V, 4):
        s = mask(S)
        for i in V:
            if i in S:
                continue
            if any(((1 << i) | mask(P)) in D and
                   ((1 << i) | (s ^ mask(P))) in D for P in combinations(S, 2)):
                continue
            out.append([(arc(i, j), s ^ (1 << j)) for j in S if (s ^ (1 << j)) in D])
    for i, k in combinations(V, 2):
        for j, l in combinations([u for u in V if u not in (i, k)], 2):
            if (mask((i, j, l)) in D or mask((k, j, l)) in D or
                (mask((i, k, j)) in D and mask((i, k, l)) in D)):
                continue
            out.append([(arc(i, j), arc(k, l)), (arc(i, l), arc(k, j))])
    return out


def colorable(groups):
    """符号付き成分を併合しながら、各行の相異なる1組を選ぶ。"""
    def solve(color, pending):
        todo = []
        for group in pending:
            if any(color[u] == -color[v] for u, v in group):
                continue
            candidates = [(u, v) for u, v in group if color[u] != color[v]]
            if not candidates:
                return False
            todo.append(candidates)
        if not todo:
            return True
        todo.sort(key=len)
        for u, v in todo[0]:
            a, b = color[u], color[v]
            merged = [-a if c == b else a if c == -b else c for c in color]
            if solve(merged, todo[1:]):
                return True
        return False

    return solve(list(range(1, 178)), groups)


def test(no, h):
    D = triples(PALETTES[no - 1])
    pure, options, clash = constraints(D)
    n = [3 + (i == h) for i in V]
    base = 460 + 27 * len(D) + 9 * sum(bool(t & (1 << h)) for t in D)
    base -= sum(comb(n[i], 3) for i in V if i not in pure)
    groups = clauses(D)
    counts = Counter()
    examples = {}

    def inspect(chosen, score):
        absent = {arc(i, j) for i in V for j in V if chosen[i] & (1 << j)}
        remaining = [[(u, v) for u, v in g if u not in absent and v not in absent] for g in groups]
        assert all(remaining)
        ok = colorable(remaining)
        counts[base - score, ok] += 1
        if ok:
            examples.setdefault(base - score, chosen)

    best = max_missing(n, options, clash, visit=inspect, floor=base - 768)
    assert 760 <= base - best <= 768 and counts
    expected = {(1, 3): 30, (1, 5): 24, (4, 3): 21, (9, 3): 9, (10, 1): 6}
    assert sum(counts.values()) == expected[no, h] and not examples
    print("palette", no, "H", h, "counts", sorted(counts.items()), "feasible examples", examples, flush=True)


if __name__ == "__main__":
    for no, h in [(1, 3), (1, 5), (4, 3), (9, 3), (10, 1)]:
        test(no, h)
