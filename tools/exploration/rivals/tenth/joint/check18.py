"""Independent direct 9+9 windows for color palette 5, size-four color 5.

These constants are a feasibility witness. The search is not required.
"""
from itertools import combinations

LEFT = """012 034 035 045 345 456 222 333 444 555 666 001 003 004 005 006
          113 114 115 116 022 122 224 225 033 334 335 044 344 445 055 155
          355 455 556 366 466 566""".split()
RIGHT = """012 016 026 123 124 126 136 236 000 111 222 333 444 555 666
           001 002 005 006 011 112 113 116 022 122 223 224 226 033 133 233
           336 144 244 344 446 155 255 556 066 166 266 366""".split()
COLOR = "0001112223334445555666"


def validate():
    labels = {x: "".join(COLOR[i] for i in x) for x in combinations(range(22), 3)}
    left = {x for x, label in labels.items() if label in LEFT}
    right = {x for x, label in labels.items() if label in RIGHT}
    assert (len(left), len(right), len(left & right)) == (512, 508, 173)
    table = sorted(left-right)+sorted(left & right)+sorted(right-left)
    assert len(table) == len(set(table)) == 847
    index = {x: i for i, x in enumerate(table)}
    seen = set()
    for row in combinations(range(22), 6):
        for a in combinations(row, 3):
            if a in left:
                b = tuple(x for x in row if x not in a)
                if b in right:
                    break
        else:
            raise AssertionError(row)
        i, j = sorted((index[a], index[b]))
        assert 0 <= i < 512 and 339 <= j < 847
        v = i | (j-339) << 9
        assert v < 1 << 18 and v not in seen
        assert sorted(table[v & 511] + table[339+(v >> 9)]) == list(row)
        seen.add(v)
    assert len(seen) == 74613
    print("Two fixed windows 512/508, overlap 173, physical 847, verified", len(seen))


if __name__ == "__main__":
    validate()
