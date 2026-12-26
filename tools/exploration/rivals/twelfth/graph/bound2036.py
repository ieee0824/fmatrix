"""先頭512枠を固定した場合に、同じ後半1枠を共用できない3+3行を取り出す。"""
from argparse import ArgumentParser
from pathlib import Path
from collections import Counter
from itertools import combinations
from trim_table import initial
from check_overlay_bound import mixed_cover


def candidates(prefix):
    tri = [sum(1 << j for j in s) for s in combinations(range(11), 3)]
    owners = {x << (11*b): [] for x in tri for b in (0, 1)}
    for k, x in enumerate(prefix):
        owners[x].append(k//64)
    assert all(owners.values())
    supplied = [set(prefix[g::8]) for g in range(8)]
    rows = {}
    for i, x in enumerate(tri):
        for j, y in enumerate(tri):
            z = y << 11
            if (any(z in supplied[g] for g in owners[x])
                    or any(x in supplied[g] for g in owners[z])):
                continue
            # 列番号は、群番号とその逆側に置く三つ組の順位の組。
            options = tuple(165*g+j for g in owners[x])+tuple(165*g+i for g in owners[z])
            assert len(options) == len(set(options))
            rows[165*i+j] = options
    return rows


def packing(rows):
    degree = Counter(c for cols in rows.values() for c in cols)
    bits = {z: sum(1 << c for c in cols) for z, cols in rows.items()}
    best = set()
    for mode in range(4):
        def rank(z):
            vals = [degree[c] for c in rows[z]]
            if mode == 0:
                return len(vals), sum(vals), z
            if mode == 1:
                return sum(vals), len(vals), z
            if mode == 2:
                return sum(k*k for k in vals), len(vals), -z
            return len(vals), max(vals), -min(vals), -z
        used = 0
        selected = set()
        order = sorted(rows, key=rank)
        for z in order:
            if not bits[z] & used:
                selected.add(z)
                used |= bits[z]
        # ある1件を外すと互いに素な2件を入れられる場合だけ修正する。
        for _ in range(3):
            occupied = {c: z for z in selected for c in rows[z]}
            choices = {}
            edits = 0
            for z in order:
                if z in selected:
                    continue
                clashes = {occupied[c] for c in rows[z] if c in occupied}
                if len(clashes) != 1:
                    continue
                old = next(iter(clashes))
                if old not in selected:
                    continue
                if old not in choices:
                    choices[old] = z
                else:
                    prev = choices[old]
                    if bits[prev] & bits[z]:
                        continue
                    if (bits[prev] | bits[z]) & (used ^ bits[old]):
                        continue
                    selected.remove(old)
                    selected.update((prev, z))
                    used ^= bits[old]
                    used |= bits[prev] | bits[z]
                    edits += 1
            if not edits:
                break
        if len(selected) > len(best):
            best = selected
    # 全候補が互いに素であることを整数ビット集合と別の方法で照合。
    columns = [c for z in best for c in rows[z]]
    assert len(columns) == len(set(columns))
    return best


def main():
    parser = ArgumentParser()
    parser.add_argument('fixed', nargs='?', default=Path(__file__).resolve().parents[1]/"modes/fixed2048.py")
    parser.add_argument('--list', action='store_true')
    args = parser.parse_args()
    prefix, suffix = initial(args.fixed)
    rows = candidates(prefix)
    chosen = packing(rows)
    both = (1 << 11)-1
    fixed_mixed = sum(bool(x & both) and bool(x >> 11)
                      for group in suffix for x in group)
    assert fixed_mixed == 1166
    mixed = 0
    for side in (0, 1):
        groups = [{x >> (11*side) for x in prefix[64*g:64*g+64]}
                  for g in range(4*side, 4*(side+1))]
        a, b = (mixed_cover(groups, k) for k in (1, 2))
        mixed += 55*a+11*b
        print('片側', side, '混成自由の1点・2点残し下限', a, b)
    print('未被覆の3+3行、同じ後半1枠で兼ねられない行', len(rows), len(chosen))
    print('先頭固定の下限、混成固定・混成自由', 512+fixed_mixed+len(chosen),
          512+mixed+len(chosen))
    if args.list:
        print('証人の行番号', sorted(chosen))


if __name__ == '__main__':
    main()
