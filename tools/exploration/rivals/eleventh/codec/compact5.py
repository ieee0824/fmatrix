"""Five fixed instructions, at most 1 KiB and exactly 836 numerical entries.

Python standard library only. Enumerates all 74,613 distinct inputs and checks
the physical addresses decoded from one canonical 17-bit word per input.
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
PAIRS = ((4, 9), (6, 10), (5, 7), (3, 8))


def p(a, c, b):
    a, c = a % 11, c % 11
    assert a != c and b in (0, 1)
    return (2049 << a) | (1 << (c + 11*b))


def q(t, x, f):
    return sum(1 << ((x+y) % 11 + 11*((f >> i) & 1))
               for i, y in enumerate(SHAPE[t]))


def layout():
    table = [q(t, x, f) for x in range(11) for t in (0, 1) for f in range(8)]
    table += [q(2, x, f) for x in range(11) for f in range(8)]
    table += [q(3, 0, f) for f in range(8)]
    assert len(table) == 272
    table += [p(c+d, c, b) for c in range(11)
              for pair in PAIRS for d in pair for b in range(2)]
    assert len(table) == 448
    table += [p(c+d, c, b) for c in range(11) for d in (1, 2) for b in range(2)]
    assert len(table) == 492
    table += [q(t, x, f) for t in range(3, 7) for x in range(11)
              if (t, x) != (3, 0) for f in range(8)]
    assert len(table) == len(set(table)) == 836
    return table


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
            omission = next(pair for pair in PAIRS if 11-k in pair)
            assert PAIRS.index(omission) == (1, 0, 3, 2, 1)[k-1]
            pivot = (sum(omission)-(11-k)+k) % 11
            assert pivot == (7, 6, 6, 9, 4)[k-1]
            for u, v in combinations((i for i in range(1, 11) if i != k), 2):
                for i in range(2):
                    for j in range(2):
                        if v >= 3:
                            a, b = (u, v) if u == pivot else (v, u)
                            assert a >= 3 and (b-k) % 11 not in omission
                            s, t = p(c+a, c, i), p(c+b, d, j)
                        elif k in (3, 4):
                            assert (u, v) == (1, 2)
                            s, t = q(k-3, c+1, j << 2), q(0, c, 6+i)
                        else:
                            assert (u, v, k) == (1, 2, 5)
                            s, t = q(0, c, i), q(3, c+1, 3+(j << 2))
                        assert s | t == p(c+v, c, i) | p(c+u, d, j)
                        yield 2, s, t
    for triple in combinations(range(11), 3):
        for z, c in enumerate(triple):
            b, a = triple[(z+1) % 3], triple[(z+2) % 3]
            if (b-c) % 11 <= 3 and (a-c) % 11 >= 3:
                yield 3, p(a, c, 0), p(b, c, 1)
                break
        else:
            raise AssertionError(triple)


def windows(required):
    starts = []
    for t in sorted(required):
        if not starts or t >= starts[-1]+8:
            # Latest legal start covering t, including the final four slots.
            starts.append(min(t & ~3, 828))
    assert all(0 <= a <= 828 and a % 4 == 0 for a in starts)
    return starts


def decode(w, desc):
    s = w & 511
    ix = (w >> 4) & 1023
    b = desc[ix]
    f = (w >> 14) & 7
    t = f + (b << 2)
    return s, t


def verify():
    table = layout()
    rid = {v: i for i, v in enumerate(table)}
    partners = [set() for _ in range(31)]
    source, tally = {}, [0]*4
    for h, left, right in supports():
        assert left & right == 0 and left.bit_count() == right.bit_count() == 3
        mask = left | right
        assert mask < (1 << 22) and mask not in source
        s, t = rid[left], rid[right]
        assert s < 492
        partners[s >> 4].add(t)
        source[mask] = s, t
        tally[h] += 1
    assert len(source) == comb(22, 6) and tally == [29568, 36960, 7920, 165]
    raw = {}
    slot = []
    for g, use in enumerate(partners):
        starts = windows(use)
        print("group", g, "T count", len(use), "windows", len(starts), end=" ")
        print("Q/core/tail", [len(windows(v)) for v in (
            {t for t in use if t < 272 or t >= 492},
            {t for t in use if 272 <= t < 448},
            {t for t in use if 448 <= t < 492})])
        assert len(starts) <= 32
        slot.append({t: next((k, t-a) for k, a in enumerate(starts) if a <= t < a+8)
                     for t in use})
        for k, a in enumerate(starts):
            raw[32*k+g] = a//4
    desc = bytes(raw.get(i, 0) for i in range(max(raw)+1))
    assert len(desc) <= 1024
    seen, examples, used_s, used_t = set(), {}, set(), set()
    for mask, (s, t) in source.items():
        k, f = slot[s >> 4][t]
        w = s | (k << 9) | (f << 14)
        assert 0 <= w < (1 << 17) and w not in seen
        seen.add(w)
        x, y = decode(w, desc)
        assert (x, y) == (s, t) and table[x] | table[y] == mask
        used_s.add(x)
        used_t.add(y)
        h = ((mask >> 11) & mask).bit_count()
        label = "QQ" if h == 2 and x < 272 else str(h)
        examples.setdefault(label, (format(w, "017b"), (x, y), (w >> 4) & 1023))
    print("supports", len(seen), "hist", tally, "physical", len(table),
          "S", len(used_s), "T", len(used_t), "used", len(used_s | used_t))
    print("D entries", len(raw), "max index", max(raw), "bytes", len(desc),
          "full bytes", 1024, "6B", 6*len(table)+len(desc), "8B", 8*len(table)+len(desc))
    print("examples", examples)
    return table, desc, seen


if __name__ == "__main__":
    verify()
