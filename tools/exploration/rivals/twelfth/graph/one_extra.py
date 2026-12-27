"""固定先頭と固定混成で実表長2033を許し、3＋3の355枠を調べる。

354証人からの1択に1枠だけ加えた場合をビット並列で調べる。
残る組は実現例と限らない。0組のときだけ不可と結論できる。
"""
from argparse import ArgumentParser
from pathlib import Path
from functools import reduce
from operator import or_
from bound2036 import candidates, packing
from pair_switch import start
from equality import bitset, bits


def union(values):
    return reduce(or_, values, 0)


def add_masks(values):
    # 各ビット位置ごとに、値1の個数をビットスライスで返す。
    digits = []
    for carry in values:
        j = 0
        while carry and j < len(digits):
            digits[j], carry = digits[j] ^ carry, digits[j] & carry
            j += 1
        if carry:
            digits.append(carry)
    return digits


def at_least(digits, count, universe):
    if count >> len(digits):
        return 0
    result = universe
    for i, digit in enumerate(digits):
        if count >> i & 1:
            result &= digit
        else:
            result |= digit
    return result & universe


def verify_arithmetic():
    pool = [45, 188, 243, 215, 68, 197, 9, 12, 2, 0, 0]
    for n in range(1, len(pool)+1):
        digits = add_masks(pool[:n])
        for k in range(n+2):
            expected = bitset(i for i in range(8)
                              if sum(v >> i & 1 for v in pool[:n]) >= k)
            assert expected == at_least(digits, k, 255)


def prepare(ways, chosen):
    blocks = [ways[r] for r in sorted(chosen)]
    owner = {c: i for i, block in enumerate(blocks) for c in block}
    assert len(owner) == sum(map(len, blocks))
    # 同じ行の全候補のうち、証人のどれかに属する候補だけを core とする。
    clauses = []
    for options in ways.values():
        core = tuple(c for c in options if c in owner)
        cond = []
        for b in {owner[c] for c in core}:
            reject = tuple(c for c in blocks[b] if c not in core)
            if reject:
                outside = tuple(c for c in core if owner[c] != b)
                cond.append((reject, outside))
        clauses.append((bitset(options), core, cond))
    clauses.sort(key=lambda v: len(v[1]))
    return blocks, clauses


def propagate(blocks, clauses, mixed, high, rounds):
    # ビット番号 c は追加1枠を群 c//165 の局所三つ組 c%165 にする仮定。
    initial = (1 << 1320)-1
    live = initial
    poss = [initial ^ (1 << c) for c in range(1320)]
    for turn in range(rounds):
        before = poss[:]
        old = live
        for extras, core, conditions in clauses:
            live &= extras | union(poss[c] for c in core)
            if not live:
                return live, turn+1
            for reject, outside in conditions:
                can = extras | union(poss[c] for c in outside)
                for c in reject:
                    poss[c] &= can
        for w in blocks:
            live &= union(poss[c] for c in w)
        for g in range(8):
            cap = 190 + (g == high) - mixed[g]
            inside = [union(poss[c] for c in w if c//165 == g) for w in blocks]
            outside = [union(poss[c] for c in w if c//165 != g) for w in blocks]
            extra = ((1 << 165)-1) << (165*g)
            required = add_masks([extra]+[initial ^ v for v in outside])
            offered = add_masks([extra]+inside)
            live &= ~at_least(required, cap+1, initial)
            live &= at_least(offered, cap, initial)
            if not live:
                return live, turn+1
            full = at_least(required, cap, initial)
            tight = initial ^ at_least(offered, cap+1, initial)
            for w, inc, exc in zip(blocks, inside, outside):
                for c in w:
                    if c//165 == g:
                        poss[c] &= ~(full & exc)
                    else:
                        poss[c] &= ~(tight & inc)
        if old == live and poss == before:
            break
    return live, turn+1


def main():
    parser = ArgumentParser()
    parser.add_argument('fixed', nargs='?', default=Path(__file__).resolve().parents[1]/"modes/fixed2048.py")
    parser.add_argument('--rounds', type=int, default=3)
    parser.add_argument('--high', nargs='*', type=int, default=list(range(8)))
    args = parser.parse_args()
    assert args.rounds > 0
    verify_arithmetic()
    prefix, old = start(args.fixed)
    ways = candidates(prefix)
    witness = packing(ways)
    assert len(witness) == 354
    blocks, clauses = prepare(ways, witness)
    mask = (1 << 11)-1
    mixed = [sum(bool(x & mask) and bool(x >> 11) for x in row) for row in old]
    assert sum(mixed) == 1166
    for h in args.high:
        assert 0 <= h < 8
        live, turns = propagate(blocks, clauses, mixed, h, args.rounds)
        print('191枠の群、反復回数、追加候補数、先頭10個', h, turns,
              live.bit_count(), list(bits(live))[:10])


if __name__ == '__main__':
    main()
