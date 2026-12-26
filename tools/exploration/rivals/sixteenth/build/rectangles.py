"""Ordered half tables for the 3 fixed transfer and no-move layouts.

Local input bits follow internal/indexpanel/subsets_transfer.go. No
external imports. The resulting rectangle program uses source-mask
indices packed as bytes and a 3-byte header per rectangle.
"""
from collections import defaultdict
from dataclasses import dataclass
from itertools import product


@dataclass
class Rectangles:
    # Local bit positions, then masks in the corresponding half table.
    low_bits: tuple
    high_bits: tuple
    low: tuple
    high: tuple
    # (first low position, number of lows, number of consecutive highs)
    runs: tuple
    masks: tuple


def split(n, part, move=True):
    if n == 32:
        size = 11 if part == 0 else 10 + int(move)
        low = (0, 1, 2, 3) + (() if part == 0 else (8, 9))
    elif n == 36:
        size = 11 if part == 0 else 12 + int(move)
        low = tuple(range(6))
    else:
        assert n == 40
        size = 13
        low = (0, 1, 2, 3, 4, 10, 11)
    return low, tuple(i for i in range(size) if i not in low)


def table_masks(n, part, move=True):
    # (group size, ordinary count, number of visible bits).
    if n == 32:
        groups = [(4, 2, 4), (4, 2, 4), (4, 2, 3 if part == 0 else 2)]
        t = 8
    elif n == 36:
        groups = [(6, 3, 6), (6, 3, 5)] if part == 0 else [(6, 3, 6), (6, 2, 6)]
        t = 6
    else:
        assert n == 40
        groups = [(5, 2, 5), (5, 2, 5)] + ([(5, 2, 3)] if part < 2 else [(5, 2, 2), (5, 2, 1)])
        move = False
        t = None
    size = sum(m for _, _, m in groups)
    allowed, ordinary = set(), set()
    for x in range(1 << size):
        above = below = j = 0
        for s, d, m in groups:
            k = ((x >> j) & ((1 << m) - 1)).bit_count()
            above += max(0, k - min(m, d))
            below += max(0, max(0, d + m - s) - k)
            j += m
        if max(above, below) <= 1:
            allowed.add(x)
        if above == below == 0:
            ordinary.add(x)
    if not move:
        return allowed
    if part:
        return allowed | {x | (1 << size) for x in ordinary}
    return {x for x in allowed if x in ordinary or not x & (1 << t) or (x ^ (1 << t)) not in allowed}


def pick(x, bits):
    return sum(((x >> j) & 1) << i for i, j in enumerate(bits))


def spread(x, bits):
    return sum(((x >> i) & 1) << j for i, j in enumerate(bits))


def make(n, part, move=True):
    lo, hi = split(n, part, move)
    masks = table_masks(n, part, move)
    observed = defaultdict(set)
    for x in masks:
        observed[pick(x, hi)].add(pick(x, lo))
    first = {32: 4, 36: 6, 40: 5}[n]

    def key(v):
        k = (v & ((1 << first) - 1)).bit_count()
        tie = 0
        if n == 40 and part < 2:
            hit = v >> 5 == 3
            tie = int(hit != (k == 1))
        return k, tie, v

    low = tuple(sorted(set.union(*observed.values()), key=key))
    rank = {v: i for i, v in enumerate(low)}
    intervals = defaultdict(list)
    for h, actual in observed.items():
        pos = sorted(rank[z] for z in actual)
        assert pos == list(range(pos[0], pos[0] + len(pos))), (n, part, move, h, pos)
        intervals[pos[0], len(pos)].append(h)
    runs, high, out = [], [], []
    for offset, width in sorted(intervals, key=lambda item: (-item[1], item[0])):
        hs = sorted(intervals[offset, width])
        high.extend(hs)
        runs.append((offset, width, len(hs)))
        for h in hs:
            for l in low[offset:offset+width]:
                out.append(spread(l, lo) | spread(h, hi))
    assert runs[0][:2] == (0, len(low))
    assert len(out) == len(masks) and set(out) == masks
    assert all(0 <= v < 256 for v in low + tuple(high))
    assert all(0 <= z < 256 for r in runs for z in r)
    return Rectangles(lo, hi, low, tuple(high), tuple(runs), tuple(out))


def check(n, part, move):
    p = make(n, part, move)
    # Directly compare all entries, four wrapping 16-bit lanes. h0 is the
    # smallest high mask accepting the whole low list, in output position 0.
    for lane in range(4):
        def value(mask):
            return sum((47 * i + 53 * lane + 3) % 256 - 128 for i in range(16) if mask & (1 << i))
        low = [value(spread(x, p.low_bits)) for x in p.low]
        high = [value(spread(x, p.high_bits)) for x in p.high]
        seed = 65529 + lane
        first = [(x + high[0] + seed) % 65536 for x in low]
        out = first.copy()
        start = 0
        for a, w, count in p.runs:
            for j in range(max(start, 1), start + count):
                out.extend((v + high[j] - high[0]) % 65536 for v in first[a:a+w])
            start += count
        assert out == [(value(x) + seed) % 65536 for x in p.masks]
    return p


def main():
    fixed = {32: (2364, 13, 244), 36: (4890, 12, 288), 40: (11400, 15, 450)}
    for n, move in product((32, 36, 40), (True, False)):
        plans = [check(n, j, move) for j in range(3)]
        size = sum(len(p.masks) for p in plans)
        runs = sum(len(p.runs) for p in plans)
        halves = sum(len(p.low) + len(p.high) for p in plans)
        if move:
            assert (size, runs, halves) == fixed[n], (n, size, runs, halves)
        print(n, "move" if move else "plain", "slots", size, "runs", runs, "half source bytes", halves,
              "program bytes", 3*runs + halves)
        for i, p in enumerate(plans):
            print(i, "low/high", len(p.low), len(p.high), "h0", p.high[0], "runs", p.runs)


if __name__ == "__main__":
    main()
