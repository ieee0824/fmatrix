"""Five fixed-position index instructions and at most 2 KiB of descriptors.

Derived from lookup13.py by the modes participant. Self-contained Python.
The checker constructs the actual physical layout, including the holes in S.
"""

from itertools import combinations
from math import comb


SHAPE = ((0, 1, 2), (0, 1, 3), (0, 2, 3), (0, 1, 4),
         (0, 2, 4), (0, 1, 5), (0, 2, 5))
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
               for i, y in enumerate(SHAPE[t]))


def groups():
    for c in range(11):
        yield "core", [p(c+d, c, b) for d in (3, 7, 4, 8, 5, 9, 6, 10)
                       for b in range(2)]
    for x in (0, 4, 8):
        yield "tail", [p(c+d, c, b) for c in range(x, min(11, x+4))
                       for d in (1, 2) for b in range(2)]
    for x in range(11):
        yield "q01", [q(t, x, f) for t in (0, 1) for f in range(8)]
    for x in range(0, 11, 2):
        yield "q22", [q(2, r, f) for r in range(x, min(11, x+2)) for f in range(8)]


def physical(rows):
    table = [None] * 836
    for g, (name, row) in enumerate(rows):
        assert len(row) <= 16 and len(row) % 4 == 0
        for j, mask in enumerate(row):
            table[16*g+j] = mask
    free = [i for i, x in enumerate(table) if x is None]
    rest = [q(t, x, f) for t in range(3, 7) for x in range(11) for f in range(8)]
    assert len(free) == len(rest) == 352
    for i, x in zip(free, rest):
        table[i] = x
    assert len(set(table)) == 836
    rid = {v: i for i, v in enumerate(table)}
    for t in range(7):
        for x in range(11):
            assert len({rid[q(t,x,f)] // 4 for f in range(8)}) == 2
    return table, rid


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
                for b in range(2):
                    for f in range(8):
                        s, t = p(a, c, b), q(u, c+r, f)
                        yield (1, t, s) if u < 3 else (1, s, t)
    for c in range(11):
        for k in range(1, 6):
            d = (c+k) % 11
            banned = 11-k
            mate = banned + 4 if banned < 7 else banned - 4
            pivot = (mate+k) % 11
            assert pivot in (4, 7)
            for u, v in combinations((i for i in range(1, 11) if i != k), 2):
                for i in range(2):
                    for j in range(2):
                        if v == 2:
                            assert u == 1 and k >= 3
                            yield 2, p(c+2, d, j), p(c+1, c, i)
                        else:
                            a, b = (u, v) if u == pivot else (v, u)
                            assert a >= 3 and (b-k) % 11 not in (banned, mate)
                            yield 2, p(c+a, c, i), p(c+b, d, j)
    for triple in combinations(range(11), 3):
        for z, c in enumerate(triple):
            b, a = triple[(z+1) % 3], triple[(z+2) % 3]
            if (b-c) % 11 <= 3 and (a-c) % 11 >= 3:
                yield 3, p(a, c, 0), p(b, c, 1)
                break
        else:
            raise AssertionError(triple)


def decode(w, desc):
    s = w & 511
    ix = (w >> 4) & 2047
    b = desc[ix]
    lo = (w >> 15) & 3
    t = lo + (b << 2)
    return s, t


def verify():
    rows = list(groups())
    assert len(rows) == 31
    table, rid = physical(rows)
    blocks = [set() for _ in rows]
    parts = [[set() for h in range(4)] for _ in rows]
    source, tally = {}, [0]*4
    for kind, left, right in supports():
        assert left & right == 0 and left.bit_count() == right.bit_count() == 3
        assert left | right < (1 << 22)
        assert left | right not in source
        s, t = rid[left], rid[right]
        g = s >> 4
        assert g < len(rows) and left in rows[g][1]
        blocks[g].add(t >> 2)
        parts[g][kind].add(t >> 2)
        source[left | right] = s, t
        tally[kind] += 1
    assert len(source) == comb(22, 6)
    assert tally == [29568, 36960, 7920, 165]
    raw = {}
    for g, ((name, row), keys) in enumerate(zip(rows, blocks)):
        lengths = [len(z) for z in parts[g]]
        print("group", g, name, "S", len(row), "blocks", len(keys), lengths)
        bound = dict(core=63, tail=64, q01=60, q22=62)[name]
        assert len(keys) <= bound
        blocks[g] = {x: k for k, x in enumerate(sorted(keys))}
        for block, k in blocks[g].items():
            assert 0 <= block < 209 and 0 <= k < 64
            raw[32*k+g] = block
    desc = bytes(raw.get(j, 0) for j in range(max(raw)+1))
    assert len(desc) <= 2048
    seen, examples = set(), {}
    for mask, (s, t) in source.items():
        g = s >> 4
        k = blocks[g][t >> 2]
        w = s | (k << 9) | ((t & 3) << 15)
        assert w < (1 << 17) and w not in seen
        seen.add(w)
        x, y = decode(w, desc)
        assert (x, y) == (s, t) and table[x] | table[y] == mask
        h = ((mask >> 11) & mask).bit_count()
        examples.setdefault(h, (format(w, "017b"), (s, t), (w >> 4) & 2047))
    print("supports", len(seen), "hist", tally, "physical", len(table))
    print("descriptor entries", len(raw), "max index", max(raw), "bytes", len(desc),
          "full bytes", 2048, "6B", 6*len(table)+len(desc), "8B", 8*len(table)+len(desc))
    print("examples", examples)
    return table, desc, seen


if __name__ == "__main__":
    verify()
