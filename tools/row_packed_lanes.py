"""Enumerate every zero-filling shift and mask for four packed 8-bit codes."""
import argparse
from itertools import product


def schedules(j):
    # Only bits 3..11 may survive: byte addresses are 8-aligned, under 4096.
    # Bits of other codes must be absent and all eight own bits must survive.
    own = 255 << (8*j)
    for k in range(-31,32):
        shift = lambda x: (x<<k)&0xffffffff if k>=0 else x>>(-k)
        data = shift(own)
        other = shift(0xffffffff^own)
        if data.bit_count()!=8:
            continue
        for mask in range(0,4096,8):
            if data&mask!=data or other&mask:
                continue
            for invert in (False,True):
                image = tuple(mask & (shift(i<<(8*j)) ^ (-int(invert))) for i in range(256))
                assert len(set(image))==256
                # Canonicalize masks differing only on shifted-in zeros.
                yield image


def audit():
    functions = [set(schedules(j)) for j in range(4)]
    assert list(map(len,functions))==[5,4,4,5]
    image = {(j,u):frozenset(u) for j,row in enumerate(functions) for u in row}
    kinds = {frozenset(range(0,4096,16)):"even",frozenset(range(8,4096,16)):"odd",
             frozenset(range(0,2048,8)):"low",frozenset(range(2048,4096,8)):"high"}
    assert set(image.values())==set(kinds)
    all_choices = 0
    valid = []
    for pairs in [((0,1),(2,3)),((0,2),(1,3)),((0,3),(1,2))]:
        for choice in product(*functions):
            all_choices += 1
            parts = [image[j,u] for j,u in enumerate(choice)]
            if all(parts[a].isdisjoint(parts[b]) for a,b in pairs):
                valid.append((pairs,tuple(kinds[x] for x in parts)))
    assert len(valid)==8
    assert set(valid)=={
        (((0,1),(2,3)),("odd","even","low","high")),
        (((0,2),(1,3)),("odd","low","even","high")),
    }
    print("functions",list(map(len,functions)),"assignments",all_choices,
          "valid",len(valid),"distinct layouts",len(set(valid)))
    for width in (1,2,4,8,16,32,64,128,256):
        words = set()
        for rank in range(width):
            for j in range(4):
                code = width-1-rank if j in (0,3) else rank
                expect = (2*rank+1,2*rank,2*width+rank,3*width+rank)[j]
                for neighbor in (0,0xffffffff):
                    x = (neighbor & ~(255<<(8*j))) | (code<<(8*j))
                    u = 8*(width-1)
                    addr = ((2*u+8)&~(x<<4),2*u&(x>>4),u&(x>>13),(2*u+8)&~(x>>21))[j]
                    assert 16*width*(j//2)+addr==8*expect
                words.add(expect)
        assert words==set(range(4*width))
    print("checked nine power-of-two widths including 1 and 256")


if __name__=="__main__":
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("--check",action="store_true",required=True)
    cli.parse_args()
    audit()
