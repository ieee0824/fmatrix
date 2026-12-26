"""Generate and verify 2 UBFX + MOVHU for the 17-bit 22-column format.

Only Python's standard library is needed. The verifier does not use the
previous encoder, a search procedure, the Go implementation or its tables.
"""
from itertools import combinations
from math import comb

QFORM = ((0, 1, 2), (0, 1, 3), (0, 2, 3), (0, 1, 4),
         (0, 2, 4), (0, 1, 5), (0, 2, 5))
# DIRECT17.md's 42 six-color witnesses and 30 four-color witnesses.
SIX = tuple(bytes.fromhex(s) for s in (
    "03 13 23 04 33 43 14 55 24 05 53 63 34 65 44 15 35 25 45",
    "04 14 24 05 34 44 15 36 25 45",
    "04 14 24 05 57 54 34 44 15 64 36 25 35"))
FOUR = bytes.fromhex("21 41 57 11 31 51 01 12 61 02 22 03 42 32 "
                     "13 23 04 14 43 52 62 33 34 53 63 35 54 64 55 65")


def p(a, c, b):
    a, c = a % 11, c % 11
    assert a != c and b in (0, 1)
    return (2049 << a) | (1 << (c + 11*b))


def q(t, x, f):
    return sum(1 << ((x+y) % 11 + 11*((f >> i) & 1))
               for i, y in enumerate(QFORM[t]))


def supports():
    for t, row in enumerate(SIX):
        for code in row:
            u, r = divmod(code, 16)
            for x in range(11):
                for i in range(8):
                    for j in range(8):
                        yield 0, q(t, x, i), q(u, x+r, j)
    for code in FOUR:
        u, r = divmod(code, 16)
        for c in range(11):
            for a in range(11):
                if a == c or (1 << a) & q(u, c+r, 0):
                    continue
                for i in range(2):
                    for j in range(8):
                        s, t = p(a, c, i), q(u, c+r, j)
                        yield (1, t, s) if u < 3 else (1, s, t)
    for c in range(11):
        for k in range(1, 6):
            d = (c+k) % 11
            for u, v in combinations((i for i in range(1, 11) if i != k), 2):
                # Avoid delta 1 and 2 on the first side.
                for i in range(2):
                    for j in range(2):
                        if v >= 3:
                            yield 2, p(c+v, c, i), p(c+u, d, j)
                        else:
                            assert (u, v) == (1, 2) and k >= 3
                            yield 2, p(c+v, d, j), p(c+u, c, i)
    for triple in combinations(range(11), 3):
        for z, c in enumerate(triple):
            b, a = triple[(z+1) % 3], triple[(z+2) % 3]
            if (b-c) % 11 <= 5 and (a-c) % 11 >= 3:
                yield 3, p(a, c, 0), p(b, c, 1)
                break
        else:
            raise AssertionError(triple)


def groups():
    for c in range(11):
        yield "core", 253, [p(c+d, c, b) for d in range(3, 11) for b in range(2)]
    for r in (0, 4, 8):
        yield "tail", 256, [p(c+d, c, b) for c in range(r, min(11, r+4))
                            for d in (1, 2) for b in range(2)]
    for x in range(11):
        yield "q01", 224, [q(t, x, f) for t in (0, 1) for f in range(8)]
    for r in range(0, 11, 2):
        yield "q22", 252, [q(2, x, f) for x in range(r, min(11, r+2))
                           for f in range(8)]


def verify(active_groups=None, group_bits=5, pos_bits=4):
    raw = list(groups() if active_groups is None else active_groups)
    wordbits = 17
    within = wordbits - group_bits - pos_bits
    stride = 1 << within
    assert len(raw) <= 1 << group_bits
    by_s = {}
    for g, (_, _, row) in enumerate(raw):
        assert len(row) <= 1 << pos_bits
        for j, s in enumerate(row):
            assert s not in by_s
            by_s[s] = (j << group_bits) | g
    assert len(by_s) == 484
    candidates = [set() for _ in raw]
    source = {}
    hist = [0]*4
    for kind, s, t in supports():
        assert s & t == 0 and s.bit_count() == t.bit_count() == 3
        assert (s | t) not in source
        source[s | t] = s, t
        hist[kind] += 1
        g = by_s[s] & ((1 << group_bits) - 1)
        candidates[g].add(t)
    # All generated supports are distinct subsets of cardinality 6 in [0,22).
    assert all(m < 1 << 22 for m in source)
    assert len(source) == comb(22, 6)
    assert hist == [29568, 36960, 7920, 165]
    right = [None]*836
    for s, i in by_s.items():
        right[i] = s
    other = sorted(set().union(*candidates) - by_s.keys())
    free = [i for i, x in enumerate(right) if x is None]
    assert len(free) == len(other)
    for x, i in zip(other, free):
        right[i] = x
    assert len(set(right)) == 836
    rid = {x: i for i, x in enumerate(right)}
    table = []
    for g, ((family, bound, row), values) in enumerate(zip(raw, candidates)):
        print(g, family, "S", len(row), "T", len(values))
        assert len(values) <= bound <= stride
        part = {x: k for k, x in enumerate(sorted(values))}
        candidates[g] = part
        table.extend(rid[x] for x in sorted(values))
        if g + 1 < len(raw):
            table.extend([0] * (stride - len(values)))
    words = set()
    for m, (s, t) in source.items():
        i = rid[s]
        g = i & ((1 << group_bits) - 1)
        w = (i << within) | candidates[g][t]
        assert 0 <= w < 1 << wordbits
        # The two bitfield extractions use a 64-bit word in the actual code.
        # Any bits below and above a row are ignored.
        s_id = w >> within
        addr = w & ((1 << (wordbits-pos_bits))-1)
        t_id = table[addr]
        assert (right[s_id], right[t_id]) == (s, t)
        assert right[s_id] | right[t_id] == m
        words.add(w)
    assert len(words) == len(source)
    print("classes", hist, "supports", len(words), "right", len(right),
          "row_bits", wordbits, "descriptor_bits", wordbits-pos_bits,
          "lanes_bytes", 2*len(table), "full_stride_bytes", 2*stride*len(raw))
    return right, table, words


if __name__ == "__main__":
    verify()
