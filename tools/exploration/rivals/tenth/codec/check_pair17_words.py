"""Independent decoder for all 17-bit words. No search and no encoder import."""
from collections import Counter
from itertools import combinations
from math import comb


TRI = ((0, 1, 2), (0, 1, 3), (0, 2, 3), (0, 1, 4),
       (0, 2, 4), (0, 1, 5), (0, 2, 5))
HELPER = bytes.fromhex(
    "001500160017001c011c021c00180019001d011d021d072f001e011e021e0023"
    "012302231e05102f152f001b001f011f021f0730002001200220002401240224"
    "2403103009340e3400250125022510342a040127"
    "0708090e0a0b0f3610150c0d112612162829171c1d131f14182122191a1b")
assert len(HELPER) == 114


def tri(index, phase, signbits):
    a, t = divmod(index, 7)
    return tuple((p + a + phase) % 11 + 11 * ((signbits >> j) & 1)
                 for j, p in enumerate(TRI[t]))


def mixed(doubled, single, side):
    return (doubled, doubled + 11, single + 11 * side)


def pair(i):
    a, b = divmod(i, 5)
    return a, (a + 1 + b) % 11


def checked(x):
    if not 0 <= x < (1 << 17):
        return 'range'
    if x >= 65536:
        i, tail = divmod(x - 65536, 2048)
        y, signs = divmod(tail, 16)
        if i >= 30 or y >= 110:
            return 'h1 range'
        c, diff = divmod(y, 10)
        a = (c + 1 + diff) % 11
        t = tri(HELPER[84+i], c, signs >> 1)
        assert c not in {v % 11 for v in t}
        if a in {v % 11 for v in t}:
            return 'h1 collision'
        return 1, mixed(a, c, signs & 1), t
    if x < 43008:
        i, tail = divmod(x, 1024)
        phase, signs = divmod(tail, 64)
        if phase >= 11:
            return 'h0 range'
        return 0, tri(HELPER[2*i], phase, signs & 7), tri(HELPER[2*i+1], phase, signs >> 3)
    if x < 45056:
        return 'reserved'
    if x < 49152:
        a, b, c = x & 15, (x >> 4) & 15, (x >> 8) & 15
        if not a < b < c < 11:
            return 'h3 noncanonical'
        return 3, mixed(a, c, 0), mixed(b, c, 1)
    r, tail = divmod(x - 49152, 256)
    w, sides = divmod(tail, 4)
    if r >= 55 or w >= 55:
        return 'h2 range'
    a, b = pair(r)
    c, d = pair(w)
    if {a, b} & {c, d}:
        return 'h2 collision'
    return 2, mixed(a, c, sides & 1), mixed(b, d, sides >> 1)


def main():
    rejected, valid = Counter(), Counter()
    first, second, supports = Counter(), Counter(), set()
    for w in range(1 << 17):
        result = checked(w)
        if isinstance(result, str):
            rejected[result] += 1
            continue
        h, s, t = result
        support = tuple(sorted(s + t))
        assert len(set(support)) == 6 and support not in supports
        assert len({x % 11 for x in support}) == 6 - h
        supports.add(support)
        first[tuple(sorted(s))] += 1
        second[tuple(sorted(t))] += 1
        valid[h] += 1
    assert valid == {0: 29568, 1: 36960, 2: 7920, 3: 165}
    assert rejected == {'h0 range': 13440, 'reserved': 2048, 'h3 noncanonical': 3931,
                        'h2 range': 4284, 'h2 collision': 4180,
                        'h1 range': 12736, 'h1 collision': 15840}
    assert len(supports) == comb(22, 6) and all(
        h in supports for h in combinations(range(22), 6))
    assert len(first) == 484 and len(second) == len(set(first) | set(second)) == 836
    print('valid', valid, 'rejected', rejected)
    print('supports', len(supports), 'S', len(first), 'T', len(second),
          'max partners per S', max(first.values()))
    print('T-count by mixed S delta', [
        max(first[tuple(sorted(mixed(d, c, b)))] for c in range(11)
            for d in [(c+delta) % 11] for b in (0, 1)) for delta in range(1, 11)])
    print('four-hole origin counts by delta',
          [sum(delta not in tri(t, 0, 0) for t in HELPER[84:]) for delta in range(1, 11)])
    print('six-hole assignments by first triple', Counter(t % 7 for t in HELPER[:84:2]))


if __name__ == '__main__':
    main()
