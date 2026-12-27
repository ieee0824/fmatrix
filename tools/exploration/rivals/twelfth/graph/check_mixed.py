"""固定S四群に対し、5点を全て打つ T の対の最小数を検査する。

候補の組は1側あたり4×55、本体の各行は462ビット整数で表す。
分岐の上限に到達した場合は保留として扱う。
"""
from argparse import ArgumentParser
from pathlib import Path
from trim_table import initial
from check_overlay_bound import masks, ceildiv


def incidence(groups):
    points = masks(5)
    index = {v: i for i, v in enumerate(points)}
    columns = []
    owners = [[] for _ in points]
    for group in groups:
        for pair in masks(2):
            hits = sorted(index[t | pair] for t in group if not t & pair)
            for i in hits:
                owners[i].append(len(columns))
            columns.append(hits)
    assert len(points) == 462 and len(columns) == 220
    assert all(owners)
    return columns, owners


def dual(cols, owners, steps):
    # もっとも重い列の成分を減らす。判定と最終照合はいずれも整数。
    weights = [1 << 50]*len(owners)
    sums = [len(c) << 50 for c in cols]
    total = sum(weights)
    lower = 0
    proof = None
    for step in range(steps+1):
        cost = max(sums)
        current = ceildiv(total, cost)
        if current > lower:
            lower, proof = current, weights[:]
            if lower >= 13:
                break
        c = sums.index(cost)
        for i in cols[c]:
            dec = weights[i] >> (3 if step < 300 else 4)
            total -= dec
            weights[i] -= dec
            for v in owners[i]:
                sums[v] -= dec
    assert min(proof) >= 0
    assert ceildiv(sum(proof), max(sum(proof[i] for i in c) for c in cols)) == lower
    return lower


def decide(cols, owners, k, limit):
    sets = [sum(1 << j for j in rows) for rows in cols]
    choices = [sum(1 << j for j in ids) for ids in owners]
    all_rows = (1 << len(owners))-1
    nodes = 0
    visited = set()

    def walk(uncovered, left):
        nonlocal nodes
        if not uncovered:
            return ()
        if not left or (uncovered, left) in visited:
            return False
        if nodes >= limit:
            return None
        nodes += 1
        visited.add((uncovered, left))
        needed = uncovered.bit_count()
        score = [(uncovered & x).bit_count() for x in sets]
        largest = sorted(score, reverse=True)[:left]
        if sum(largest) < needed:
            return False
        # 解の各列に必要な被覆数。残る列に上位 left-1 個を全て許す。
        threshold = max(1, needed-sum(largest[:-1]))
        eligible = sum(1 << i for i, val in enumerate(score) if val >= threshold)
        pivot = None
        count = len(cols)+1
        bits = uncovered
        while bits:
            bit = bits & -bits
            options = choices[bit.bit_length()-1] & eligible
            n = options.bit_count()
            if not n:
                return False
            if n < count:
                count, pivot = n, options
            bits ^= bit
        order = [j for j in range(len(cols)) if pivot >> j & 1]
        for j in sorted(order, key=lambda z: -score[z]):
            result = walk(uncovered & ~sets[j], left-1)
            if result is None:
                return None
            if result is not False:
                return (j,)+result
        return False

    outcome = walk(all_rows, k)
    if outcome is not False and outcome is not None:
        check = 0
        for j in outcome:
            check |= sets[j]
        assert check == all_rows and len(outcome) <= k
    return outcome, nodes


def main():
    p = ArgumentParser()
    p.add_argument('fixed', nargs='?', default=Path(__file__).resolve().parents[1]/"modes/fixed2048.py")
    p.add_argument('--limit', type=int, default=1500)
    p.add_argument('--dual', type=int, default=1200)
    args = p.parse_args()
    prefix, suffix = initial(args.fixed)
    lower = []
    for side in range(2):
        groups = [{x >> (11*side) for x in prefix[64*g:64*g+64]}
                  for g in range(4*side, 4*side+4)]
        cols, owners = incidence(groups)
        # fixed2048 の各5+1の固定1点を0とした、既知の13枠を直接照合。
        witness = []
        for i in range(4):
            for j, pair in enumerate(masks(2)):
                item = (pair << (11*side)) | (1 << (11*(1-side)))
                if item in suffix[4*side+i]:
                    witness.append(55*i+j)
        assert len(witness) == 13 and len({z for j in witness for z in cols[j]}) == 462
        bound = max(10, dual(cols, owners, args.dual))
        print('側、重みの下限', side, bound)
        assert bound <= 13
        # 12枠がないと示せれば、下の小さい件数も同時に除かれる。
        if bound < 13:
            solution, nodes = decide(cols, owners, 12, args.limit)
            if solution is False:
                bound = 13
                print('12枠不可、節点数', nodes)
            elif solution is None:
                print('12枠保留、節点数', nodes)
            else:
                print('12枠以下の候補、節点数', [(j//55, masks(2)[j%55])
                       for j in solution], nodes)
        lower.append(bound)
    print('固定先頭の混成下限', 880+11*sum(lower))


if __name__ == '__main__':
    main()
