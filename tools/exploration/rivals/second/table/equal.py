"""Equal six-bit offsets and three sign flags. Run separately from check.py."""
import check as c

base_build, base_encode = c.build, c.encode
c.LEFT = [h-5 for h in c.H]
c.RIGHT = [4]*c.N
c.GROUPS, c.INDEX, c.TAG = c.layout(equal=True)
c.FIRST = [next(i for i,(j,_) in enumerate(c.TAG) if j == b) for b in range(c.N)]
tags = [(j, bit) for j in range(c.N) for bit in range(1 << (c.W[c.ORDER[j][2]]-7))]
assert len(tags) == 24
mask = 0x03f03f03f03f


def build(b):
    state = base_build(b)
    expanded, small = [], []
    for j,hi in tags:
        old = state[1][c.FIRST[j]]
        q = old >> 45
        starts = [c.HALF[m] for m in c.ORDER[j]]
        starts[2] += 64*hi
        ext = (old >> 33) & 4095
        assert ext == 1280 + sum(len(items) for items in c.GROUPS[:j])
        expanded.append(sum(x << (12*i) for i,x in enumerate(starts))
                        | (ext << 36) | (q << 48))
        small.append(sum((x >> 6) << (5*i) for i,x in enumerate(starts))
                     | (((ext-1280) >> 2) << 15) | (q << 23))
    assert max(small) < 1 << 26
    return state, expanded, small


def encode(x, last, support):
    old,span,j,z = base_encode(x,last,support)
    a, b, d = old & 63, (old >> 6) & 63, (old >> 12) & 127
    tag = tags.index((j,d >> 6))
    assert z < 64
    word = a | ((d & 63) << 6) | (b << 12) | (z << 18) | (old & (7 << 24)) | (tag << 27)
    return word,span,j,z


def decode(word, all_tables):
    state, full, small = all_tables
    tag = word >> 27
    lo = word & 0xffffff
    offsets = (lo | (lo << 18)) & mask
    assert [((offsets >> (12*i)) & 4095) for i in range(4)] == [
        lo & 63, (lo >> 12) & 63, (lo >> 6) & 63, (lo >> 18) & 63]
    short = small[tag]
    bases = sum(((short >> (5*i)) & 31) << (12*i+6) for i in range(3))
    bases |= (1280 + (((short >> 15) & 255) << 2)) << 36
    bases |= (short >> 23) << 48
    assert bases == full[tag]
    ids = full[tag] + offsets
    acc = (ids >> 48) << 46
    for i in range(4):
        value = state[0][(ids >> (12*i)) & 4095]
        acc += -value if i < 3 and (word >> (24+i)) & 1 else value
    assert acc % 2 == 0
    total = (acc & ((1 << 49)-1)) >> 1
    return [((total >> (12*i)) & 4095)-2048 for i in range(4)]


if __name__ == '__main__':
    c.build, c.encode, c.decode = build, encode, decode
    c.check('--exhaustive' in c.argv, actual_tags=len(tags))
