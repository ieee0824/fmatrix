"""Independent verifier for 17-bit supports via an 8-bit S and 12-bit T key.

The first three groups of points A, B, C have cardinalities 6, 8, 8.
All choices are given explicitly. No external tables or search are needed.
"""
from itertools import combinations
from math import comb


def mask(a=(), b=(), c=()):
    return (sum(1 << i for i in a) | sum(1 << (i+6) for i in b) |
            sum(1 << (i+14) for i in c))


def outside_g(t):
    """0 for X-majority, 1 for Y-majority, within one 8-point set."""
    return int(sum(x >= 4 for x in t) >= 2)


def extra(base):
    """Four three-point sets replicated in the opposite group."""
    other = 4 - base
    yield (base, base+2, base+3)
    for i, j in ((0, 1), (0, 2), (1, 2)):
        yield tuple(sorted((base+i, base+j, other)))


def outside_split(t):
    """For a 3..6 subset of an 8-point set return (group, S subset)."""
    x = tuple(i for i in t if i < 4)
    y = tuple(i for i in t if i >= 4)
    if len(t) == 3:
        return outside_g(t), t
    if len(t) == 6:
        return outside_g(t[3:]), t[3:]
    if len(t) == 5:
        major, minor = (x, y) if len(x) > len(y) else (y, x)
        base = 4 if major[0] >= 4 else 0
        pair = (base, base+1) if base in major and base+1 in major else (base+2, base+3)
        assert all(v in t for v in pair)
        s = tuple(v for v in t if v not in pair)
        return outside_g(s), s
    assert len(t) == 4
    if len(x) == len(y) == 2:
        return 0, x + y[:1]
    major, minor, u = (x, y, 0) if len(x) > len(y) else (y, x, 1)
    if not minor:
        return 1-u, (major[0], major[2], major[3])
    if minor[0] % 4:
        return u, major
    # The largest of three labels has positive local index. The other
    # two have local indices among 0,1,2 as required by extra().
    return 1-u, tuple(sorted(major[:2] + minor))


def mix_group(t):
    """The six ordinary B labels form three ordered pairs."""
    assert 1 <= t <= 6
    return (t-1)//2


def choose_pair(x, y):
    """The group of the chosen label points to the next group."""
    if x in (0, 7):
        return y
    if y in (0, 7):
        return x
    gx, gy = mix_group(x), mix_group(y)
    if gx == gy:
        return max(x, y)
    return x if (gx+1) % 3 == gy else y


def choose_b(b):
    regular = tuple(z for z in b if 1 <= z <= 6)
    if not regular:
        assert 7 in b
        return 7
    if len(b) == 4:
        return max(regular)
    if len(regular) == 1:
        return regular[0]
    if len(regular) == 2:
        return choose_pair(*regular)
    assert len(b) == len(regular) == 3
    labels = [mix_group(z) for z in regular]
    if len(set(labels)) == 2:
        return next(z for z in regular if labels.count(mix_group(z)) == 1)
    # If all three pairs contribute, pair 2 contributes 5 or 6.
    # Leaving that point on the T side gives 2 more pairs in group 0 or 1.
    return regular[0] if regular[2] == 5 else regular[1]


def layout():
    rows = [[] for _ in range(8)]
    rows[0] = [mask(a=t) for t in combinations(range(6), 3)]
    for i, a in enumerate(combinations(range(6), 2)):
        for b in range(1, 8):
            g = 1+mix_group(b) if b < 7 else 0 if i < 9 else 1+(i-9)//2
            rows[g].append(mask(a=a, b=(b,)))
    for h, encode in ((4, lambda t: mask(b=t)), (6, lambda t: mask(c=t))):
        for t in combinations(range(8), 3):
            rows[h+outside_g(t)].append(encode(t))
        for u in range(2):
            for t in extra(4*u):
                rows[h+1-u].append(encode(t))
    assert [len(r) for r in rows] == [29] + [32]*7
    return rows


def select(a, b, c, mixed):
    na, nb, nc = len(a), len(b), len(c)
    if nc >= 4 or (nc == 3 and (na == 1 or b == (0,))):
        u, t = outside_split(c)
        return 6+u, mask(c=t)
    if nb >= 3 and na < 2:
        u, t = outside_split(b)
        return 4+u, mask(b=t)
    if na == 2:
        take_mixed = True
    elif na == 3:
        take_mixed = ((nb == 1 and b[0] not in (0, 7)) or
                      (nb == 2 and b[0] == 0 and b[1] != 7))
    else:
        assert na >= 4
        take_mixed = any(1 <= z <= 6 for z in b)
    if take_mixed:
        if na <= 3:
            pair = a[-2:]
        elif na == 4:
            # Every four-set in three disjoint pairs contains one whole pair.
            left = next((i, i+1) for i in (0, 2, 4) if i in a and i+1 in a)
            pair = tuple(i for i in a if i not in left)
        else:
            # Every five-set in two disjoint triples contains a whole triple.
            assert na == 5
            left = (0, 1, 2) if a[:3] == (0, 1, 2) else (3, 4, 5)
            pair = tuple(i for i in a if i not in left)
        s = mask(a=pair, b=(choose_b(b),))
        return mixed[s], s
    return 0, mask(a=a[-3:])


def verify():
    rows = layout()
    cells = [{s: (j << 3) | g for j, s in enumerate(row)}
             for g, row in enumerate(rows)]
    assert all(len(row) == len(d) for row, d in zip(rows, cells))
    mixed = {s: g for g in range(4) for s in rows[g]}
    partners = [set() for _ in range(8)]
    supports = []
    for support in combinations(range(22), 6):
        a = tuple(i for i in support if i < 6)
        b = tuple(i-6 for i in support if 6 <= i < 14)
        c = tuple(i-14 for i in support if i >= 14)
        g, s = select(a, b, c, mixed)
        m = mask(a, b, c)
        t = m ^ s
        assert s in cells[g] and s.bit_count() == t.bit_count() == 3
        assert not (s & t)
        partners[g].add(t)
        supports.append((m, g, s, t))
    n = [len(u) for u in partners]
    print("T sets", n)
    assert all(k <= bound for k, bound in zip(n, (510, 504, 504, 504, 504, 504, 508, 508)))
    unique_s = set().union(*rows)
    assert len(unique_s) == 237
    masks = unique_s | set().union(*partners)
    right = [None]*(len(masks)+16)
    for g in range(8):
        for s, j in cells[g].items():
            right[j] = s
    free = [k for k, v in enumerate(right) if v is None]
    other = sorted(masks - unique_s)
    assert len(free) == len(other)
    for j, t in zip(free, other):
        right[j] = t
    assert set(right) == masks and len(right) <= 1556
    phys = {x: j for j, x in enumerate(right)}
    table, slot = [], []
    for g, part in enumerate(partners):
        slot.append({s: j for j, s in enumerate(sorted(part))})
        table.extend(phys[x] for x in sorted(part))
        if g < 7:
            table.extend([0]*(512-len(part)))
    seen = set()
    for m, g, s, t in supports:
        w = (cells[g][s] << 9) | slot[g][t]
        assert 0 <= w < (1 << 17)
        first = w >> 9
        second = table[w & 4095]
        assert (right[first], right[second]) == (s, t)
        assert right[first] | right[second] == m
        seen.add(w)
    assert len(seen) == comb(22, 6)
    print("supports", len(seen), "S distinct", len(unique_s),
          "T distinct", len(set().union(*partners)), "right", len(right),
          "D bytes", 2*len(table), "padded", 8192)
    for size in (6, 8):
        print("entry", size, "total bytes", size*len(right)+2*len(table))
    return right, table


if __name__ == "__main__":
    verify()
