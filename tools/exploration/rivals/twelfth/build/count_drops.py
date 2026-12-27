"""Count all tight exception supports through 3 rows without synthesizing T.

The scanner needs only the transposed RREF. Return entries indexed by
(number of excluded rows, rank drop), plus cumulative outside masks.
"""
from itertools import combinations, combinations_with_replacement
from math import comb

from short_core import P, normal, reduce_rows, subtract


def scan(trans, w):
    """trans is the RREF dictionary returned by reduce_rows(zip(*window))."""
    free = tuple(i for i in range(w) if i not in trans)
    masks = {}
    zeros = 0
    for p, i in enumerate(free):
        masks[tuple(int(p == j) for j in range(len(free)))] = 1 << i
    for i in trans:
        scale, v = normal(tuple((-trans[i][j]) % P for j in free))
        if scale:
            masks[v] = masks.get(v, 0) | (1 << i)
        else:
            zeros |= 1 << i
    two = zeros
    buckets = [[] for _ in free]
    pairs = triples = 0
    for key, m in masks.items():
        n = m.bit_count()
        if n >= 2:
            two |= m
            pairs += comb(n, 2)
            triples += comb(n, 3)
        buckets[key.index(1)].append(key)
    three = two
    lines = 0
    for bucket in buckets:
        for k, a in enumerate(bucket):
            seen = {}
            for b in bucket[k+1:]:
                _, d = normal(subtract(b, 1, a))
                # d starts later. In contrast, the entries held in seen[d]
                # start at the same position as a and b and precede b.
                third = seen.get(d, 0) | masks.get(d, 0)
                if third:
                    lines += masks[a].bit_count() * masks[b].bit_count() * third.bit_count()
                    three |= masks[a] | masks[b] | third
                seen[d] = seen.get(d, 0) | masks[b]
    z = zeros.bit_count()
    counts = {(1, 1): z, (2, 1): pairs, (3, 1): lines,
              (2, 2): comb(z, 2), (3, 2): z * pairs + triples, (3, 3): comb(z, 3)}
    return counts, (zeros, two, three)


def check(window):
    from check_short import kernel
    w, n = len(window), len(window[0])
    rank = n - len(kernel(window, n))
    counts, masks = scan(reduce_rows(zip(*window)), w)
    expected = {k: 0 for k in counts}
    union = 0
    for b in (1, 2, 3):
        for lost in combinations(range(w), b):
            kept = [a for i, a in enumerate(window) if i not in lost]
            ortho = kernel(kept, n)
            if all(any(sum(x * y for x, y in zip(window[i], h)) % P
                       for h in ortho) for i in lost):
                delta = rank - (n - len(ortho))
                expected[b, delta] += 1
                union |= sum(1 << i for i in lost)
        assert union == masks[b-1]
    assert counts == expected, (window, counts, expected)


if __name__ == "__main__":
    from check_short import grouped, lift
    done = 0
    for w in range(1, 7):
        for vals in combinations_with_replacement(range(4), w):
            check(tuple((x & 1, x >> 1, 1) for x in vals))
            done += 1
    for words in [("000", "100", "010", "001", "111", "110", "110"),
                  ("00", "10", "01", "11", "11")]:
        window = tuple(tuple(map(int, s)) + (1,) for s in words)
        check(window)
        check(window[::-1])
        done += 2
    assert done == 213
    for q in (25, 32):
        clean, fixtures, _, _ = grouped(q)
        for delta, (_, dirty, _) in fixtures.items():
            window = tuple(lift(row) for row in dirty + clean)
            counts, masks = scan(reduce_rows(zip(*window)), 64)
            assert counts[3, delta] == 1 and masks[2] == 7
            assert sum(n for (b, d), n in counts.items() if d == delta) == 1
    print("OK", done, "small windows and 6 degree-16 windows")
