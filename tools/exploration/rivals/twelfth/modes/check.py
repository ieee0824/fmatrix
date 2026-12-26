"""Verify fixed 8- and 16-window certificates, with no search or random state."""
from itertools import combinations
from math import comb
from witness import W4, W8


def choose(n, k):
    return [sum(1 << i for i in p) for p in combinations(range(n), k)]


def inspect(w):
    one, two, sets, classes, last = (w[k] for k in
            ("one", "two", "sides", "label", "extras"))
    h = len(sets)
    assert h in (4, 8)
    assert all(len(x) == h for x in (one, two, last))
    triples = choose(11, 3)
    assert len(classes) == len(triples)
    assert sorted(classes.count(i) for i in range(4)) == [41, 41, 41, 42]
    owner = dict(zip(triples, classes))
    for t, k in owner.items():
        actual = {i % 4 for i, row in enumerate(sets) if t in row}
        assert k in actual
        if h == 8:
            assert (k+1) % 4 in actual
    # Verify the decompositions solely on the 11-point universe first.
    for delta, extension in enumerate((one, two, last), start=1):
        assert all(0 <= x < 2048 and x.bit_count() == delta
                   for row in extension for x in row)
        hits = {s | t for row, ext in zip(sets, extension)
                for s in row for t in ext if not (s & t)}
        assert hits == set(choose(11, 3 + delta))

    g = (2*h).bit_length()-1
    l, r = 6, 17-g-6
    first, second = [None]*(1 << (l+g)), [None]*(1 << (r+g))
    usage = []
    for a in range(2*h):
        side, local = divmod(a, h)
        shift = 11*side
        other = 11-shift
        s = [m << shift for m in sets[local]]
        t = []
        for d, palette in enumerate((one, two), 1):
            for x in palette[local]:
                for y in choose(11, 3-d):
                    t.append((x << shift) | (y << other))
        start = (local + side) % 4
        t += [m << other for m in triples if (owner[m]-start) % 4 < 8//h]
        t += [m << shift for m in last[local]]
        assert len(s) == len(set(s)) == 1 << l
        assert len(t) == len(set(t)) <= 1 << r
        assert all(0 <= x < 1 << 22 and x.bit_count() == 3 for x in s+t)
        usage.append(len(t))
        for i, x in enumerate(s):
            first[(i << g) | a] = x
        for j, y in enumerate(t):
            second[(a << r) | j] = y
    # Direct UBFX fields. For multiple representations choose the lowest word.
    encode = {}
    legal = 0
    for code in range(1 << 17):
        s = first[code >> r]
        t = second[code & ((1 << (r+g)) - 1)]
        if t is None or s & t:
            continue
        legal += 1
        encode.setdefault(s | t, code)
    assert len(encode) == comb(22, 6)
    for x in choose(22, 6):
        code = encode[x]
        assert x == first[code >> r] | second[code & ((1 << (r+g))-1)]
    distinct = set(first+second) - {None}
    print("g,l,r", (g, l, r), "T", usage, "words", legal, "supports", len(encode),
          "distinct", len(distinct), "assigned", len(first)+sum(usage),
          "allocated", len(first)+len(second))
    return first, second, encode


if __name__ == "__main__":
    inspect(W4)
    inspect(W8)
