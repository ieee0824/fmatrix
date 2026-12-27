"""混成を作り直す場合も、3＋3の両方向に177枠ずつ置けるかを調べる。

先頭512枠の所属を保ち、群別の条件は使わない。保留は証明に使わない。
"""
from argparse import ArgumentParser
from pathlib import Path
from itertools import combinations
from bound2036 import candidates, packing
from pair_switch import start
from equality import Solver, bits
from trim_table import compact, check


def main():
    p = ArgumentParser()
    p.add_argument('fixed', nargs='?', default=Path(__file__).resolve().parents[1]/"modes/fixed2048.py")
    p.add_argument('--limit', type=int, default=100)
    args = p.parse_args()
    prefix, old = start(args.fixed)
    ways = candidates(prefix)
    witnesses = packing(ways)
    assert len(witnesses) == 354
    low = (1 << 11)-1
    mixed = [{x for x in row if x & low and x >> 11} for row in old]
    assert all(sum(map(len, mixed[k:k+4])) == 583 for k in (0, 4))
    triples = [sum(1 << j for j in v) for v in combinations(range(11), 3)]

    def decode(c):
        g, i = divmod(c, 165)
        return g, triples[i] << (11*(1-g//4))

    preferred = {c for c in range(8*165) if decode(c)[1] in old[c//165]}
    side = 4*190-583
    assert 2*side == len(witnesses)
    solver = Solver(ways, witnesses, preferred, (side, side), args.limit)
    first = (1 << (4*165))-1
    solver.labels = [first, first << (4*165)]
    result = solver.walk(solver.all)
    print('両側の3＋3枠、簡約後の行数、節点数', side, len(solver.clauses), solver.nodes)
    if result is None:
        print('保留')
        return
    if result is False:
        print('両方向に177枠ずつは不可。固定先頭の実表長は2033以上')
        return
    chosen = set(bits(result))
    assert len(chosen) == 354 and (result & first).bit_count() == side
    assert all(chosen.intersection(v) for v in ways.values())
    rows = [set(r) for r in mixed]
    for c in chosen:
        g, t = decode(c)
        rows[g].add(t)
    print('等分可、既存の混成を入れた群別の件数', list(map(len, rows)))
    print('2036から除外', [decode(c) for c in sorted(preferred-chosen)])
    print('2036から追加', [decode(c) for c in sorted(chosen-preferred)])
    if max(map(len, rows)) <= 192:
        cells, perm = compact(prefix, rows)
        print('置換', perm)
        check(cells)


if __name__ == '__main__':
    main()
