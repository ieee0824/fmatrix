"""Verify the 7-op rotation decoder by comparison to tenth/joint/templates17.py.

Run from the fmatrix repository root, or pass its path as the first argument.
Only sorted unique template order is assumed; a changed order still works.
"""

from collections import Counter
from itertools import combinations
from pathlib import Path
import sys

root = Path(sys.argv[1]) if __name__ == "__main__" and len(sys.argv) > 1 else Path(__file__).resolve().parents[5]
sys.path.insert(0, str(root.resolve() / "tools/exploration/rivals/tenth/joint"))
import templates17 as ref


C = 0x17461740
OLD = sorted({d for _, d in ref.records()})
assert len(OLD) <= 512


def new_descriptor(d):
    s0 = 2 * (d & 63)
    b, t0 = divmod(d >> 6, 76)
    assert 0 <= s0 <= 74 and 0 <= b <= 10 and t0 <= 68
    return ((5958 * b + 64 * t0) << 16) | (64 * (s0 + 1))


DESC = [new_descriptor(d) for d in OLD]


def decode(w):
    k = w & 511
    i = (w >> 9) & 31
    c = DESC[k]
    z = (c + C * i) & 0xffffffff
    g = (w >> 14) & 7
    s = (z >> 6) & 1023
    t = g + (z >> 22)
    return s, t


def relabel(h):
    a, u = divmod(h, 76)
    return 93 * a + u


def verify():
    assert C == 5952 + 65536 * 5958
    for b in range(11):
        for i in range(22):
            for carry in range(2):
                assert ((5958 * (i + b) + carry) & 65535) >> 6 == 93 * ((i + b) % 11)
    old_table = ref.physical()
    table = [0] * 1006
    for k, mask in enumerate(old_table):
        table[relabel(k)] = mask
    assert sum(not x for x in table) == 170
    first, second, addresses = set(), set(), set()
    supports, category = {}, Counter()
    checked, collisions = 0, 0
    for k, d in enumerate(OLD):
        for r in range(11):
            for lo in range(16):
                g, sign = divmod(lo, 2)
                i = r + 11 * (1 - sign)
                w = k + (i << 9) + (g << 14)
                assert 0 <= w < 131072
                s, t = decode(w)
                checked += 1
                x = 76 * r + 2 * (d & 63) + sign
                y = (76 * r + (d >> 6) + g) % 836
                assert (s, t) == (relabel(x), relabel(y))
                assert table[s] == old_table[x] and table[t] == old_table[y]
                assert table[s] and table[t]
                first.add(s)
                second.add(t)
                addresses.update((s, t))
                if table[s] & table[t]:
                    collisions += 1
                    continue
                row = table[s] | table[t]
                if row not in supports:
                    supports[row] = w
                    category[((row >> 11) & row).bit_count()] += 1
    assert len(supports) == 74613
    assert category == {0: 29568, 1: 36960, 2: 7920, 3: 165}
    for cols in combinations(range(22), 6):
        mask = sum(1 << c for c in cols)
        w = supports[mask]
        s, t = decode(w)
        assert table[s] & table[t] == 0 and table[s] | table[t] == mask
    print("descriptors", len(DESC), "helper", 4 * len(DESC), "C", hex(C))
    print("S", len(first), "T", len(second), "union", len(addresses),
          "physical", len(table), "max index", max(addresses))
    print("checked", checked, "overlap", collisions, "noncanonical",
          checked - collisions - len(supports), "outside", 131072 - checked)
    print("supports", len(supports), "by h", sorted(category.items()))
    for width in (6, 8):
        print("entry bytes", width, "total", width * len(table) + 4 * len(DESC),
              "over raw 836", width * (len(table) - 836) + 4 * len(DESC))
    for cols in ((0, 1, 2, 3, 4, 5), (0, 1, 2, 3, 4, 11),
                 (0, 1, 2, 3, 11, 12), (0, 1, 2, 11, 12, 13)):
        w = supports[sum(1 << x for x in cols)]
        k, i, g = w & 511, (w >> 9) & 31, w >> 14
        print("example", cols, format(w, "017b"), (k, i, g), hex(DESC[k]), decode(w))


if __name__ == "__main__":
    verify()
