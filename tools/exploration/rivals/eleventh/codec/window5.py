"""Five instructions, 8-entry windows beginning at multiples of four.

Needs sibling block5.py. No search. All 74,613 supports are checked.
"""

from itertools import combinations
from math import comb
from block5 import groups, p, q, supports


def layout():
    rows = list(groups())
    table = [None] * 852
    for g, (_, row) in enumerate(rows):
        for j, mask in enumerate(row):
            table[16*g+j] = mask
    assert table[176:180] == [p(d, 0, b) for d in (1, 2) for b in (0, 1)]
    table[220:224] = table[176:180]
    # Rare h=3 rows have gap cycles (3,5,3) or (4,4,3).
    table[488:499] = [p(c+8, c, 0) for c in range(11)]
    table[499] = table[0]
    rest = [q(t, x, f) for t in range(3, 7) for x in range(11) for f in range(8)]
    table[500:] = rest
    assert len(table) == 852 and len(set(table)) == 836 and None not in table
    rid = {}
    for j, atom in enumerate(table):
        rid.setdefault(atom, j)
    return table, rid


def entries():
    for h, left, right in supports():
        if h <= 1:
            yield h, left, right, None
    for c in range(11):
        for k in range(1, 6):
            d = (c+k) % 11
            for u, v in combinations((i for i in range(1, 11) if i != k), 2):
                for i in range(2):
                    for j in range(2):
                        if v >= 3:
                            s, t = p(c+v, c, i), p(c+u, d, j)
                        elif k in (3, 4):
                            assert (u, v) == (1, 2)
                            s, t = q(k-3, c+1, j << 2), q(0, c, 6+i)
                        else:
                            assert (u, v, k) == (1, 2, 5)
                            s, t = q(0, c, i), q(3, c+1, 3+(j << 2))
                        assert s | t == p(c+v, c, i) | p(c+u, d, j)
                        yield 2, s, t, None
    for triple in combinations(range(11), 3):
        for z, c in enumerate(triple):
            b, a = triple[(z+1) % 3], triple[(z+2) % 3]
            if (b-c) % 11 <= 2 and (a-c) % 11 >= 3:
                yield 3, p(a, c, 0), p(b, c, 1), None
                break
        else:
            for z, c in enumerate(triple):
                b, a = triple[(z+1) % 3], triple[(z+2) % 3]
                if (a-c) % 11 == 8 and (b-c) % 11 in (3, 4):
                    yield 3, p(a, c, 0), p(b, c, 1), 488+c
                    break
            else:
                raise AssertionError(triple)


def window(g, t):
    if 176 <= t < 220:
        # Every needed set of four or six tail colors is consecutive.
        if g < 11:
            start, width = g, 6
        elif 14 <= g <= 24:
            start, width = g-14-4, 4
        elif 25 <= g <= 30:
            start, width = 2*(g-25)-3, 4
        else:
            raise AssertionError((g, t))
        c, within = divmod(t-176, 4)
        j = (c-start) % 11
        assert j < width
        a = (start+(j & ~1)) % 11
        return 176+4*a, 4*(j & 1)+within
    offset = 500 if t >= 500 else 0
    f = (t-offset) % 8
    return t-f, f


def decode(w, desc):
    s = w & 511
    ix = (w >> 4) & 1023
    b = desc[ix]
    f = (w >> 14) & 7
    t = f + (b << 2)
    return s, t


def verify():
    table, rid = layout()
    blocks = [set() for _ in range(32)]
    parts = [[set() for _ in range(4)] for _ in range(32)]
    source, tally = {}, [0]*4
    for h, left, right, alternate in entries():
        s = rid[left] if alternate is None else alternate
        g = s // 16
        a, f = window(g, rid[right])
        assert 0 <= a <= len(table)-8 and a % 4 == 0 and 0 <= f < 8
        assert table[s] == left and table[a+f] == right
        assert left & right == 0 and left.bit_count() == right.bit_count() == 3
        assert (left | right) not in source and left | right < (1 << 22)
        source[left | right] = s, a, f
        tally[h] += 1
        blocks[g].add(a)
        parts[g][h].add(a)
    assert len(source) == comb(22, 6) and tally == [29568, 36960, 7920, 165]
    raw = {}
    for g, keys in enumerate(blocks):
        bound = 32 if g <= 24 else 31 if g <= 29 else 29 if g == 30 else 3
        print("group", g, "windows", len(keys), [len(p) for p in parts[g]])
        assert len(keys) <= bound
        blocks[g] = {x: k for k, x in enumerate(sorted(keys))}
        for a, k in blocks[g].items():
            assert 0 <= a//4 <= 211 and 0 <= k < 32
            raw[32*k+g] = a//4
    desc = bytes(raw.get(i, 0) for i in range(max(raw)+1))
    assert len(desc) <= 1024
    seen, examples, used = set(), {}, set()
    for mask, (s, a, f) in source.items():
        k = blocks[s >> 4][a]
        w = s | (k << 9) | (f << 14)
        assert 0 <= w < (1 << 17) and w not in seen
        seen.add(w)
        x, y = decode(w, desc)
        assert (x, y) == (s, a+f) and table[x] | table[y] == mask
        used.update((x, y))
        h = ((mask >> 11) & mask).bit_count()
        label = "extra" if x >= 488 else "wrap" if 220 <= y < 224 else str(h)
        examples.setdefault(label, (format(w, "017b"), (x, y), (w >> 4) & 1023))
    print("supports", len(seen), "hist", tally, "physical", len(table),
          "unique", len(set(table)), "used", len(used), "max used", max(used))
    print("D entries", len(raw), "max index", max(raw), "bytes", len(desc),
          "full bytes", 1024, "6B", 6*len(table)+len(desc), "8B", 8*len(table)+len(desc))
    print("examples", examples)
    return table, desc, seen


if __name__ == "__main__":
    verify()
