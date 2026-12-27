"""fixed2048.py の既存の先頭512枠を同時置換し、安全な末尾だけを除く。

標準では重複する後半の候補を削除し、1対1の入替えも試す。
--permutation-only なら群の置換だけで2044枠。外部ライブラリ不要。
"""
from argparse import ArgumentParser
from ast import Assign, Name, literal_eval, parse
from collections import Counter
from itertools import combinations
from math import comb
from pathlib import Path


def initial(path):
    vals = {}
    for stmt in parse(Path(path).read_text(encoding='utf8')).body:
        if isinstance(stmt, Assign) and isinstance(stmt.targets[0], Name):
            name = stmt.targets[0].id
            if name in ('PREFIX', 'OPPOSITE', 'ONE', 'TWO'):
                vals[name] = literal_eval(stmt.value)
    prefix = [x << (11*(i//256)) for i, x in enumerate(vals['PREFIX'])]
    assert len(prefix) == 512
    rows = []
    for g in range(8):
        side, i = divmod(g, 4)
        a, b = 11*side, 11*(1-side)
        need = {x << b for x in vals['OPPOSITE'][1-side][i]}
        for x in vals['ONE'][i]:
            for y, z in combinations(range(11), 2):
                need.add((x << a) | (1 << (b+y)) | (1 << (b+z)))
        for x in vals['TWO'][side][i]:
            for z in range(11):
                need.add((x << a) | (1 << (b+z)))
        rows.append(need-set(prefix[g::8]))
    assert list(map(len, rows)) == [192, 187, 189, 192, 187, 192, 192, 191]
    return prefix, rows


def compact(prefix, rows):
    order = sorted(range(8), key=lambda g: (-len(rows[g]), g))
    perm = [order.index(g) for g in range(8)]
    cells = [0]*2048
    for a, x in enumerate(prefix):
        h, i = divmod(a, 64)
        k, q = divmod(i, 8)
        cells[64*perm[h]+8*k+perm[q]] = x
    for q, row in enumerate(rows):
        assert len(row) <= 192
        for j, x in enumerate(sorted(row), 64):
            cells[8*j+perm[q]] = x
    while not cells[-1]:
        cells.pop()
    large = max(map(len, rows))
    assert len(cells) == 512+8*(large-1)+sum(len(v) == large for v in rows)
    return cells, perm


def check(cells):
    assert len(cells) <= 2048 and all(cells[:512])
    assert all(0 <= x < 1 << 22 and x.bit_count() in (0, 3) for x in cells)
    codes = {}
    legal = 0
    # 末尾のないアドレスを読む符号は一度も発行しない。
    for w in range(len(cells) << 6):
        x, y = cells[w & 511], cells[w >> 6]
        if not y or x & y:
            continue
        legal += 1
        codes.setdefault(x | y, w)
    assert len(codes) == comb(22, 6)
    for mask, w in codes.items():
        assert 0 <= w < 1 << 17 and w >> 6 < len(cells)
        assert mask.bit_count() == 6
        assert (cells[w & 511] | cells[w >> 6]) == mask
    print('実表長、使用枠、異なる項、合法語、6点集合',
          len(cells), sum(bool(x) for x in cells), len(set(cells)-{0}), legal, len(codes))
    return codes


def improve(prefix, rows, rounds):
    # T の後半の1枠が処理する行を数える。先頭は S と共用するため保持する。
    sides = [tuple(prefix[64*g:64*g+64]) for g in range(8)]
    owner = {}
    for g, side in enumerate(sides):
        assert len(set(side)) == 64
        for x in side:
            owner.setdefault(x, []).append(g)
    def hit(g, y):
        return [x | y for x in sides[g] if not x & y]
    def alternatives(mask):
        points = [1 << i for i in range(22) if mask >> i & 1]
        for part in combinations(points, 3):
            x = sum(part)
            for g in owner.get(x, ()):
                yield g, mask ^ x
    count = Counter()
    for g in range(8):
        for t in list(prefix[g::8])+sorted(rows[g]):
            count.update(hit(g, t))
    assert len(count) == comb(22, 6)
    before = [set(s) for s in rows]
    for turn in range(rounds):
        edits = 0
        for g in sorted(range(8), key=lambda g: (-len(rows[g]), g)):
            for t in sorted(rows[g]):
                covered = hit(g, t)
                private = [z for z in covered if count[z] == 1]
                if private:
                    # 他群が2枠以上少ないときだけ移動。最大値と同数群を優先して減らす。
                    choices = [(j, y) for j, y in alternatives(private[0])
                               if len(rows[j])+2 <= len(rows[g])]
                    if not choices:
                        continue
                    for j, y in sorted(choices, key=lambda p: (len(rows[p[0]]), p)):
                        if all(y & z == y and j in owner.get(z ^ y, ()) for z in private):
                            assert y not in rows[j] and y not in prefix[j::8]
                            rows[j].add(y)
                            count.update(hit(j, y))
                            break
                    else:
                        continue
                rows[g].remove(t)
                count.subtract(covered)
                edits += 1
        print('変更回、件数、残り', turn+1, edits, list(map(len, rows)))
        if edits == 0:
            break
    assert min(count.values()) >= 1
    print('変更前の群番号に基づく除外', [(g, sorted(b-r))
          for g, (b, r) in enumerate(zip(before, rows)) if b-r])
    print('変更前の群番号に基づく追加', [(g, sorted(r-b))
          for g, (b, r) in enumerate(zip(before, rows)) if r-b])


def build(path, rounds=0):
    prefix, rows = initial(path)
    if rounds:
        improve(prefix, rows, rounds)
    cells, perm = compact(prefix, rows)
    if not rounds:
        assert len(cells) == 2044
    print('旧群から新群への置換', perm)
    return cells


if __name__ == '__main__':
    parser = ArgumentParser()
    parser.add_argument('fixed', nargs='?', default=Path(__file__).resolve().parents[1]/'modes/fixed2048.py')
    parser.add_argument('--permutation-only', action='store_true')
    parser.add_argument('--rounds', type=int, default=4)
    args = parser.parse_args()
    check(build(args.fixed, 0 if args.permutation_only else args.rounds))
