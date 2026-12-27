"""2036案の後半のうち3+3用だけを対象に、2枠以下の局所交換を試す。
全探索を仮定した下限は主張しない。最後の検査は全6点集合で行う。
"""
from argparse import ArgumentParser
from pathlib import Path
from collections import defaultdict
from itertools import combinations
from trim_table import initial, compact, check


def start(path):
    prefix, rows = initial(path)
    # trim_table.py の単独交換結果。旧群番号のまま扱う。
    for g, t in ((0, 282624), (0, 2637824), (3, 71680),
                 (3, 397312), (5, 1092), (6, 1120)):
        rows[g].remove(t)
    for g, t in ((0, 71680), (1, 282624), (1, 397312), (2, 282624), (4, 1092)):
        rows[g].add(t)
    assert list(map(len, rows)) == [191, 189, 190, 190, 188, 191, 191, 191]
    return prefix, rows


def cross(prefix):
    triples = [sum(1 << i for i in t) for t in combinations(range(11), 3)]
    owner = {x: k for k, x in enumerate(triples)}
    hit, cover = {}, defaultdict(list)
    initial = [0]*(165*165)
    for g in range(8):
        same = [owner[x >> (11*(g//4))] for x in prefix[64*g:64*g+64]]
        common = set(prefix[g::8])
        for i, t in enumerate(triples):
            y = t << (11*(1-g//4))
            indices = [165*x+i if g < 4 else 165*i+x for x in same]
            if y in common:
                for u in indices:
                    initial[u] += 1
            else:
                col = (g, y)
                hit[col] = frozenset(indices)
                for u in indices:
                    cover[u].append(col)
    return hit, cover, initial


def metric(sizes):
    high = max(sizes)
    return (high, sizes.count(high), sum(sizes), sum(k*k for k in sizes))


def switch(prefix, rows, limit):
    hit, ways, base = cross(prefix)
    for step in range(limit):
        count = base[:]
        sizes = list(map(len, rows))
        picked = [(g, t) for g, row in enumerate(rows)
                  for t in sorted(row) if (g, t) in hit]
        for c in picked:
            for u in hit[c]:
                count[u] += 1
        assert min(count) >= 1
        private = {c: sorted(u for u in hit[c] if count[u] == 1) for c in picked}
        unique = {c: frozenset(private[c]) for c in picked}
        heavy = max(sizes)
        best = metric(sizes)
        action = None

        def consider(old, new):
            nonlocal best, action
            if set(old) & set(new) or len(set(new)) < len(new):
                return
            if any(t in rows[g] for g, t in new):
                return
            nextsizes = sizes[:]
            for g, t in old:
                nextsizes[g] -= 1
            for g, t in new:
                nextsizes[g] += 1
            score = metric(nextsizes)
            if score >= best:
                return
            # 私有の行と、削除する2枠が共同で担う行だけを確認すればよい。
            required = set().union(*(unique[c] for c in old))
            if len(old) == 2:
                required.update(u for u in hit[old[0]] & hit[old[1]] if count[u] == 2)
            if not required.issubset(set().union(*(hit[c] for c in new))):
                return
            best, action = score, (old, new)

        for c in picked:
            if not private[c]:
                consider((c,), ())
                continue
            if sizes[c[0]] < heavy:
                continue
            first = private[c][0]
            for d in ways[first]:
                if d == c:
                    continue
                missing = unique[c]-hit[d]
                if not missing:
                    consider((c,), (d,))
                # 先にcの残行、その後にeの残行を満たす候補を選ぶ。
                for e in picked:
                    if e == c or e == d:
                        continue
                    if not missing and sizes[e[0]] < heavy-1 and e[0] != d[0]:
                        continue
                    target = missing or (unique[e]-hit[d])
                    if not target:
                        consider((c, e), (d,))
                        continue
                    for f in ways[min(target)]:
                        if f in (c, d, e):
                            continue
                        if missing and not missing <= hit[f]:
                            continue
                        if not all(u in hit[d] or u in hit[f] for u in private[e]):
                            continue
                        consider((c, e), (d, f))
        if action is None:
            break
        old, new = action
        for g, t in old:
            rows[g].remove(t)
        for g, t in new:
            rows[g].add(t)
        print('交換', step+1, old, new, list(map(len, rows)))


if __name__ == '__main__':
    parser = ArgumentParser()
    parser.add_argument('fixed', nargs='?', default=Path(__file__).resolve().parents[1]/"modes/fixed2048.py")
    parser.add_argument('--steps', type=int, default=4)
    args = parser.parse_args()
    prefix, rows = start(args.fixed)
    switch(prefix, rows, args.steps)
    cells, order = compact(prefix, rows)
    print('旧群から新群への置換', order)
    check(cells)
