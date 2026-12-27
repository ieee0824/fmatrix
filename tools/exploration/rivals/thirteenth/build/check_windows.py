"""Exact three-table constructions for normal rows or one changed column.

No search, no packages, no data files. Masks stand for sets of columns.
"""
from itertools import product
from math import comb, prod


def bit(j):
    return 1 << j


def members(m):
    while m:
        x = m & -m
        yield x.bit_length() - 1
        m -= x


def cases():
    # width, normal counts, pivot, transferred column (if any),
    # three disjoint coordinate blocks before the transfer
    yield ("six6/grid36", 6, (3, 3, 3, 3, 2, 2), 11, 6,
           (list(range(11)), list(range(12, 18)) + list(range(24, 30)),
            list(range(18, 24)) + list(range(30, 36))),
           (1350, 1660, 1660), (970, 1960, 1960), (10, 11, 11))
    yield ("eight4", 4, (2,) * 8, 11, 8,
           (list(range(11)), list(range(12, 20)) + [28, 29],
            list(range(20, 28)) + [30, 31]),
           (1152, 656, 656), (764, 800, 800), (10, 10, 10))
    yield ("eight5", 5, (2,) * 8, 29, None,
           (list(range(13)), list(range(15, 28)), list(range(30, 40)) + [13, 14, 28]),
           (3700, 3700, 4000), (3700, 3700, 4000), (12, 12, 12))


def choices(normal):
    yield normal
    for i in range(len(normal)):
        for j in range(len(normal)):
            if i != j:
                yield tuple(a + (u == i) - (u == j) for u, a in enumerate(normal))


def visible(width, normal, block):
    """Describe projected states by group counts, not by particular masks."""
    sizes = tuple(sum(j // width == i for j in block) for i in range(len(normal)))
    intervals = [(max(0, d + t - width), min(d, t)) for d, t in zip(normal, sizes)]
    states = {}
    for counts in product(*(range(t + 1) for t in sizes)):
        plus = sum(max(v - high, 0) for v, (_, high) in zip(counts, intervals))
        minus = sum(max(low - v, 0) for v, (low, _) in zip(counts, intervals))
        if plus <= 1 and minus <= 1:
            states[counts] = (plus == minus == 0)
    legal = set()
    regular = set()
    for mask in range(1 << len(block)):
        cols = [block[x] for x in members(mask)]
        count = [0] * len(normal)
        for j in cols:
            count[j // width] += 1
        key = tuple(count)
        if key in states:
            key_mask = sum(bit(j) for j in cols)
            legal.add(key_mask)
            if states[key]:
                regular.add(key_mask)
    assert len(legal) == sum(prod(comb(t, v) for t, v in zip(sizes, key)) for key in states)
    return sizes, states, legal, regular


def check(name, width, normal, pivot, transfer, blocks, original, final, bits):
    n = width * len(normal)
    assert sorted(sum(blocks, []) + [pivot]) == list(range(n))
    assert sum(normal) == 16
    parts = [visible(width, normal, block) for block in blocks]
    legal = [p[2] for p in parts]
    regular = [p[3] for p in parts]
    assert tuple(map(len, legal)) == original
    # For every allowed count vector, verify each possible projected
    # count vector in each block. Independence across blocks is unnecessary.
    distributions = list(choices(normal))
    for global_counts in distributions:
        forced_normal = []
        for sizes, states, _, _ in parts:
            choices_here = [range(max(0, d + t - width), min(d, t) + 1)
                            for d, t in zip(global_counts, sizes)]
            labels = [states[c] for c in product(*choices_here)]
            assert labels
            forced_normal.append(all(labels))
        if transfer is not None:
            assert forced_normal[0] or forced_normal[1] or forced_normal[2]
    tab = [s.copy() for s in legal]
    moved = set()
    if transfer is not None:
        t = bit(transfer)
        moved = {a for a in legal[0] - regular[0] if a & t and (a ^ t) in legal[0]}
        tab[0] -= moved
        for i in (1, 2):
            tab[i] |= {b | t for b in regular[i]}
        # The column transfer is an exact identity for each possible
        # mask independently of all columns in the other two blocks.
        assert all((a ^ t) in tab[0] for a in moved)
        for i in (1, 2):
            assert all(b | t in tab[i] and not b & t for b in regular[i])
    assert tuple(map(len, tab)) == final
    assert all(m <= 1 << w for m, w in zip(final, bits))
    # Verify a four-lane signed right-hand side on several representatives
    # of every global count vector, including both directions of wrap.
    values = [tuple(((53 * i + 79 * j) & 255) - 128 for j in range(4)) for i in range(n)]
    table = []
    ids = []
    for i in range(3):
        ids.append({m: j for j, m in enumerate(sorted(tab[i]))})
        table.append([tuple(((16 * values[pivot][k] if i == 0 else 0)
                             + sum(values[j][k] - values[pivot][k] for j in members(m))) & 65535
                            for k in range(4)) for m in sorted(tab[i])])
    block_masks = [sum(bit(j) for j in block) for block in blocks]
    tested = 0
    for counts in distributions:
        for start in range(width):
            row = sum(bit(i * width + (j + start) % width)
                      for i, d in enumerate(counts) for j in range(d))
            pieces = [row & b for b in block_masks]
            if pieces[0] in moved:
                i = 1 if pieces[1] in regular[1] else 2
                assert pieces[i] in regular[i]
                pieces[0] ^= bit(transfer)
                pieces[i] |= bit(transfer)
            assert sum(pieces) == row & ~bit(pivot)
            code = sum(ids[i][pieces[i]] << sum(bits[:i]) for i in range(3))
            assert code < 1 << sum(bits)
            lookups = [table[i][(code >> sum(bits[:i])) & ((1 << bits[i]) - 1)] for i in range(3)]
            for k in range(4):
                got = (sum(v[k] for v in lookups) + 32768) % 65536 - 32768
                assert got == sum(values[j][k] for j in members(row))
            tested += 1
    print(name, "base", original, "moved", len(moved), "final", final, "entries", sum(final),
          "bits", sum(bits), "distributions", len(distributions), "rows", tested)


if __name__ == "__main__":
    for case in cases():
        check(*case)
