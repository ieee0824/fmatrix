"""先頭512を保ち、混成だけを組み直す。2036からの改善候補を全6点で検査。

4＋2は8個の局所点、5＋1は既存の局所点対（重複も保持）の担当群を試す。
側と型ごとの節点上限に達しても発見済みの候補を使える。最適性は仮定しない。
"""
from argparse import ArgumentParser
from pathlib import Path
from collections import Counter
from itertools import combinations
from pair_switch import start
from trim_table import check, compact


def masks(k):
    return [sum(1 << j for j in t) for t in combinations(range(11), k)]


def profile(assignment):
    return tuple(sum(g == h for g, _ in assignment) for h in range(4))


def insert(base, change, count=1):
    return tuple(i+count*j for i, j in zip(base, change))


def mixed_profiles(prefix, rows, side, k, limit):
    here, away = 11*side, 11*(1-side)
    groups = [set(x >> here for x in prefix[64*g:64*g+64])
              for g in range(4*side, 4*side+4)]
    # 反対側を1組に固定して既存の混成を復元する。反対側の選び方には依存しない。
    opposite = masks(3-k)[0] << away
    old = tuple((g, z) for g in range(4) for z in masks(k)
                if (z << here | opposite) in rows[4*side+g])
    assert len(old) == (8 if k == 1 else 13)
    result = {profile(old): old}
    index = {m: i for i, m in enumerate(masks(3+k))}
    full = (1 << len(index))-1
    hits = {(g, z): sum(1 << index[z | x] for x in group if not z & x)
            for g, group in enumerate(groups) for z in masks(k)}

    def covers(option):
        row = 0
        for p in option:
            row |= hits[p]
        return row

    assert covers(old) == full
    nodes = 0

    def choices(variables):
        # 各変数に対し、同じ局所点または点対を載せる群の組合せを選ぶ。
        nonlocal nodes
        options = []
        for z, n, allowed in variables:
            candidates = []
            for subset in combinations(allowed, n):
                keys = tuple((g, z) for g in subset)
                candidates.append((keys, covers(keys)))
            options.append(candidates)
        options.sort(key=len)
        union = [0]*(len(options)+1)
        for i in reversed(range(len(options))):
            union[i] = union[i+1]
            for _, hit in options[i]:
                union[i] |= hit

        def solve(i, uncovered, done):
            nonlocal nodes
            if nodes >= limit or uncovered & ~union[i]:
                return
            nodes += 1
            if i == len(options):
                assert not uncovered
                result.setdefault(profile(done), done)
                return
            mandatory = uncovered & ~union[i+1]
            for keys, hit in options[i]:
                if not mandatory & ~hit:
                    solve(i+1, uncovered & ~hit, done+keys)

        solve(0, full, ())

    if k == 1:
        # 8個が11点の全4集合を打つので全て相異なる。選ばない3点を固定。
        for missing in masks(3):
            allowed = tuple(g for g in range(4) if missing in groups[g])
            choices([(z, 1, allowed) for z in masks(1) if not missing & z])
            if nodes >= limit:
                break
    else:
        multiplicity = Counter(z for _, z in old)
        choices([(z, n, tuple(range(4))) for z, n in multiplicity.items()])
    for key, assignment in result.items():
        assert profile(assignment) == key and covers(assignment) == full
    print('側、局所点数、節点数、打切り、配分', side, k, nodes, nodes >= limit,
          sorted(result)[:12], '総数', len(result))
    return result


def find_shift(p1, p2, target, limit):
    # 少数の反対側の選び方にだけ、既存と異なる配分を採用する。
    # 何回も同じ合計へ達したら、配分の使用回数ごとに1通りだけ保持。
    a0, b0 = next(iter(p1)), next(iter(p2))
    initial = tuple(55*x+11*y for x, y in zip(a0, b0))
    if target == initial:
        return (), ()
    pool = {(initial, 0): ((), ())}
    seen = set(pool)
    for _ in range(limit):
        new = {}
        for (total, count), (left, right) in pool.items():
            for k, group, root in ((1, p1, a0), (2, p2, b0)):
                if k == 1 and len(left) >= 55 or k == 2 and len(right) >= 11:
                    continue
                for key in group:
                    if key == root:
                        continue
                    val = insert(insert(total, root, -1), key)
                    state = (val, count+(k == 1))
                    if state in seen:
                        continue
                    seen.add(state)
                    path = (left+(key,), right) if k == 1 else (left, right+(key,))
                    if val == target:
                        return path
                    new[state] = path
        pool = new
    return None


def build_side(old, side, families, assignment):
    low = (1 << 11)-1
    rows = [{x for x in row if not x & low or not x >> 11}
            for row in old[4*side:4*side+4]]
    here, away = 11*side, 11*(1-side)
    for k, family, choices in zip((1, 2), families, assignment):
        for i, w in enumerate(masks(3-k)):
            key = choices[i] if i < len(choices) else next(iter(family))
            for g, z in family[key]:
                rows[g].add((z << here) | (w << away))
    assert sum(map(len, rows)) == sum(map(len, old[4*side:4*side+4]))
    return rows


def main():
    parser = ArgumentParser()
    parser.add_argument('fixed', nargs='?', default=Path(__file__).resolve().parents[1]/"modes/fixed2048.py")
    parser.add_argument('--limit', type=int, default=15000)
    parser.add_argument('--changes', type=int, default=3)
    args = parser.parse_args()
    prefix, old = start(args.fixed)
    rows = []
    for side in (0, 1):
        families = [mixed_profiles(prefix, old, side, k, args.limit) for k in (1, 2)]
        low = (1 << 11)-1
        pure = [sum(not x & low or not x >> 11 for x in group)
                for group in old[4*side:4*side+4]]
        # 担当群により190または191枠にちょうどなる目標から試す。
        best = old[4*side:4*side+4]
        for high in (range(1) if not side else range(4)):
            target = tuple(190+(side == 1 and g == high)-v for g, v in enumerate(pure))
            path = find_shift(*families, target, args.changes)
            if path is not None:
                best = build_side(old, side, families, path)
                print('採用した変更', side, path)
                for fam, seq in zip(families, path):
                    for key in set(seq):
                        print('配分と担当群、局所マスク', key, fam[key])
                break
        rows.extend(best)
    print('後半の群別件数', list(map(len, rows)))
    cells, order = compact(prefix, rows)
    print('群の置換', order)
    check(cells)


if __name__ == '__main__':
    main()
