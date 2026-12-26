"""Six ARM64 index instructions, same 1,006-slot table as phase17.py.

Launch in the fmatrix repository root or pass its path as argv[1].
The name denotes the six-op variant of the 17-bit code.
"""

from collections import Counter
from itertools import combinations
from phase17 import OLD, ref, relabel


C = (381300 << 10) + 93


def make(d, side):
    b, t0 = divmod(d >> 6, 76)
    s0 = 2 * (d & 63) + side
    # Rotate both triples from the T phase. The S phase starts at -b.
    assert 0 <= s0 <= 75 and 0 <= b <= 10 and t0 <= 68
    hi = 381300 * ((-b) % 11) + (s0 << 12) + 32
    return (hi << 10) + t0 + 7


DESC = [make(d, side) for d in OLD for side in range(2)]
assert max(DESC) < 2**32


def decode(w):
    k = w & 1023
    i = (w >> 10) & 127
    d = DESC[k]
    z = (d + i * C) & 0xffffffff
    t = z & 1023
    s = z >> 22
    return s, t


def encode(k, r, lo):
    g, side = divmod(lo, 2)
    b = (OLD[k] >> 6) // 76
    i = ((r + b) % 11) + 11 * (7 - g)
    return (2 * k + side) + (i << 10)


def verify():
    assert C == (381300 << 10) + 93
    for i in range(88):
        for a in range(11):
            for carry in range(9):
                hi = (381300 * (i + a) + 32 + carry) % (1 << 22)
                assert (hi >> 12) == 93 * ((i + a) % 11)
    old_table = ref.physical()
    table = [0] * 1006
    for j, mask in enumerate(old_table):
        table[relabel(j)] = mask
    supports, seen = {}, set()
    first, second, valid_desc = set(), set(), set()
    category = Counter()
    collisions = 0
    for k, d in enumerate(OLD):
        for r in range(11):
            for lo in range(16):
                w = encode(k, r, lo)
                assert w not in seen and 0 <= w < 131072
                seen.add(w)
                s, t = decode(w)
                x = 76 * r + 2 * (d & 63) + (lo & 1)
                y = (76 * r + (d >> 6) + (lo >> 1)) % 836
                assert (s, t) == (relabel(x), relabel(y))
                assert table[s] == old_table[x] and table[t] == old_table[y]
                first.add(s)
                second.add(t)
                if table[s] & table[t]:
                    collisions += 1
                    continue
                row = table[s] | table[t]
                valid_desc.add(w & 1023)
                if row not in supports:
                    supports[row] = w
                    category[((row >> 11) & row).bit_count()] += 1
    assert len(seen) == len(DESC) * 88
    assert category == {0: 29568, 1: 36960, 2: 7920, 3: 165}
    for cols in combinations(range(22), 6):
        mask = sum(1 << c for c in cols)
        s, t = decode(supports[mask])
        assert table[s] & table[t] == 0 and table[s] | table[t] == mask
    print("C", hex(C), "descriptors", len(DESC), "nonempty", len(valid_desc),
          "canonical", len({w & 1023 for w in supports.values()}), "helper", len(DESC) * 4)
    print("S", len(first), "T", len(second), "union", len(first | second),
          "physical", len(table), "max", max(first | second))
    print("checked", len(seen), "overlap", collisions, "noncanonical",
          len(seen) - collisions - len(supports), "outside", 131072 - len(seen))
    print("supports", len(supports), "by h", sorted(category.items()))
    for width in (6, 8):
        print("entry bytes", width, "total", width * len(table) + 4 * len(DESC),
              "over raw 836", width * (len(table) - 836) + 4 * len(DESC))
    for cols in ((0, 1, 2, 3, 4, 5), (0, 1, 2, 3, 4, 11),
                 (0, 1, 2, 3, 11, 12), (0, 1, 2, 11, 12, 13)):
        w = supports[sum(1 << x for x in cols)]
        k, i = w & 1023, w >> 10
        print("example", cols, format(w, "017b"), (k, i), hex(DESC[k]), decode(w))


if __name__ == "__main__":
    verify()
