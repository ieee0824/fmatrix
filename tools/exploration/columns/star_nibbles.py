"""Verify the proposed 4 B row format against ordinary integer matrix products.

Inputs use the same random stream as star.py. The packed matrix contains
only the 128-byte permutation and the 4-byte rows. No file I/O.
"""
from itertools import combinations
from struct import pack, unpack_from
from star import example, profiles, recover


def encode(rows, order):
    assert sorted(order) == list(range(128))
    inverse = [0] * 128
    for pos, col in enumerate(order):
        inverse[col] = pos
    result = bytearray(order)
    contexts = [[] for _ in range(96)]
    for row in rows:
        active = sorted(inverse[j] for j in row)
        assert len(active) == 16
        word = 0
        for b in range(8):
            x, y = active[2 * b:2 * b + 2]
            assert x // 16 == y // 16 == b and x % 4 == y % 4
            group = {(0, 1): 0, (1, 2): 1, (1, 3): 2}[(x // 4 % 4, y // 4 % 4)]
            digit = 4 * group + x % 4
            word |= digit << (4 * b)
            contexts[12 * b + digit].append(sum(1 << t for t in active if t not in (x, y)))
        result.extend(pack('<I', word))
    assert len(result) == 128 + 4 * len(rows)
    witness_count = sum(any(x & y == 0 for x, y in combinations(group, 2)) for group in contexts)
    return bytes(result), witness_count


def evaluate(blob, right):
    order = blob[:128]
    table = bytearray()
    for base in range(0, 128, 16):
        centers = [right[j] for j in order[base + 4:base + 8]]
        for d in (0, 8, 12):
            leaves = [right[j] for j in order[base + d:base + d + 4]]
            for center, leaf in zip(centers, leaves):
                table.extend(pack('<4h', *(x + y for x, y in zip(center, leaf))))
    assert len(table) == 768
    for offset in range(128, len(blob), 4):
        word, = unpack_from('<I', blob, offset)
        acc = [0] * 4
        for b in range(8):
            digit = (word >> (4 * b)) & 15
            assert digit < 12
            entry = unpack_from('<4h', table, (12 * b + digit) * 8)
            for k in range(4):
                acc[k] += entry[k]
        yield tuple(acc)


def direct(rows, right):
    return [tuple(sum(right[j][k] for j in row) for k in range(4)) for row in rows]


if __name__ == '__main__':
    for m in (63, 127, 257, 511):
        certs = []
        checked_outputs = 0
        for k in range(12):
            rows, first = example(m, k)
            result = recover(profiles(rows))
            if isinstance(result, str):
                continue
            order, _, quads = result
            assert quads == 32
            blob, count = encode(rows, order)
            certs.append(count)
            for right in (first, [(-128, 127, -128, 127)] * 128,
                          [(j - 128, 127 - j, j % 2, 1 - j % 2) for j in range(128)]):
                assert list(evaluate(blob, right)) == direct(rows, right)
                checked_outputs += 4 * m
        print('m', m, 'valid', len(certs), 'all_edges_witnessed', certs.count(96),
              'min_max_witnessed', (min(certs), max(certs)), 'scalar_outputs', checked_outputs)
