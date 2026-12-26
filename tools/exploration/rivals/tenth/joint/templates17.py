"""Check a branch-free 17-bit format using one short descriptor per orbit family."""
from itertools import combinations
from pathlib import Path
import sys

sys.path.insert(0, str(Path(__file__).resolve().parents[1]/"codec"))
import pair17 as reference


def physical():
    # Every rotation advances one sector of 76 eight- or six-byte entries.
    table = [None]*836
    for h, mask in enumerate(reference.TABLE):
        if h < 220:
            a, j = divmod(h, 20)
        else:
            a, t = divmod(h-220, 56)
            j = t+20
        table[76*a+j] = mask
    assert len(set(table)) == 836
    return table


def tricolor(rank):
    a, j = divmod(rank, 7)
    return 76*a+20+8*j


def desc(s, t):
    # Normalize the phase of s. Bit 0 of s and a 3-bit offset at t
    # are supplied by the row. t can cross the end upon rotation.
    assert 0 <= s < 76 and not s % 2 and 0 <= t < 836
    return (s//2) + (t << 6)


def records():
    # Six distinct colors. First sign choices 0-1, 2-3, 4-5, 6-7.
    for i in range(42):
        a, b = (tricolor(k) for k in reference.HELPER[2*i:2*i+2])
        for hi in range(4):
            yield 0, desc(a % 76+2*hi, (b-76*(a//76)) % 836)
    # A double and four singletons. Left single at color zero.
    for rank in reference.HELPER[84:]:
        right = tricolor(rank)
        mask = reference.TABLE[220+8*rank]
        assert mask & 1 == 0
        for a in range(1, 11):
            if not (mask>>a) & 1:
                yield 1, desc(2*(a-1), right)
    # Two doubles. Normalize the first single to zero. The other
    # single is d=1..5 steps ahead. Orient the doubles by their gap
    # from d. Each group of up to four higher gaps fits a single t.
    for d in range(1, 6):
        allowed = [j for j in range(10) if (d+j+1) % 11]
        for i, low in enumerate(allowed[:-1]):
            a = (d+low+1) % 11
            remaining = allowed[i+1:]
            while remaining:
                first = remaining[0]
                yield 2, desc(2*(a-1), 76*d+2*first)
                remaining = [x for x in remaining if x >= first+4]
    # Three doubles: split one double, choose the other two as pairs.
    for mask in reference.TRI:
        c, a, b = reference.points(mask)
        assert c == 0
        yield 3, desc(2*(a-1), 2*(b-1))


def verify():
    table = physical()
    source = list(records())
    descriptors = sorted({word for _, word in source})
    assert len(descriptors) <= 512
    hit = set()
    by_class = [set() for _ in range(4)]
    for kind, word in source:
        for a in range(11):
            for lo in range(16):
                left = 76*a+2*(word & 63)+(lo & 1)
                right = (76*a+(word >> 6)+(lo >> 1)) % 836
                if table[left] & table[right]:
                    continue
                x = table[left] | table[right]
                hit.add(x)
                by_class[kind].add(x)
    want = {sum(1 << j for j in s) for s in combinations(range(22), 6)}
    assert want == hit
    print("templates", [sum(t == k for t, _ in source) for k in range(4)], len(descriptors),
          "bytes", 2*len(descriptors), "supports", len(hit))


if __name__ == "__main__":
    verify()
