"""Reuse a reserved output rectangle as scratch for factored.py.

All normal writes avoid the region. Before the final writes we snapshot
only paired X values, the necessary Y broadcasts and the tail deltas.
"""
from itertools import product
from factored import enumerate_sections, weight
from rectangles import table_masks


def reserve(n, part, move):
    if n == 36 and part == 0:
        # X offset 16 in the all-50 span (15+1). Y has t=0.
        return set(weight(6,3)[1:11]), set(weight(5,2) + weight(5,3)) & set(range(0,32,2))
    if n == 36:
        return set(weight(6,3)[:10]), set(weight(6,2)[:7 if move else 13])
    s = 4 if n == 32 else 5
    y = 3 if n == 32 and (part == 0 or move) else 5
    return set(weight(s,2)[:2]), set(weight(s,2)[:y])


def check(n, part, move):
    sx, sy, nz, z0, sections = enumerate_sections(n, part, move)
    rx, ry = reserve(n, part, move)
    rz = {z for sec in sections for pair in sec for _,_,z in pair}
    early, late = [], []
    for sec in sections:
        for pair in sec:
            flags = {x in rx and y in ry for x,y,z in pair}
            assert len(flags) == 1
            (late if True in flags else early).append(pair)
    assert all(pair[0][1:] == pair[1][1:] for pair in late)
    assert sorted(t for pair in late for t in pair) == sorted(product(rx,ry,rz))
    total, base = 2*(len(early)+len(late)), 2*len(early)
    ox = base
    oy = ox+(1<<sx)
    oz = oy+(1<<sy)
    assert oz+nz <= total
    regs = len(rx)//2+len(ry)+len(rz)-1
    assert regs <= (15 if move else 18)
    masks = [x | (y << sx) | (z << (sx + sy)) for pair in early+late for x,y,z in pair]
    assert len(masks) == len(set(masks)) == total
    assert set(masks) == table_masks(n,part,move)
    for lane in range(4):
        def value(v):
            return sum(((49*i+33*lane+63) % 256)-128 for i in range(16) if v >> i & 1)
        seed = 0xfff0 + lane
        work = [None]*total
        for z in range(nz):
            work[oz+z] = value(z << (sx+sy)) & 65535
        zbase = work[oz+z0] if nz else 0
        for x in range(1<<sx):
            work[ox+x] = (seed + zbase + value(x)) & 65535
        for y in range(1<<sy):
            work[oy+y] = value(y<<sx) & 65535
        delta = {z:(work[oz+z]-zbase) & 65535 for z in rz if z != z0}
        dest = 0
        for pair in early:
            for x,y,z in pair:
                assert dest < base
                work[dest] = (work[ox+x]+work[oy+y]+delta.get(z,0)) & 65535
                dest += 1
        assert dest == base
        xs = {x:work[ox+x] for x in rx}
        ys = {y:work[oy+y] for y in ry}
        for pair in late:
            for x,y,z in pair:
                work[dest] = (xs[x]+ys[y]+delta.get(z,0)) & 65535
                dest += 1
        assert dest == total
        assert work == [(seed+value(v)) & 65535 for v in masks]
    return (total, (len(rx),len(ry),len(rz)), total-base, oz+nz-base, regs)


if __name__ == "__main__":
    print("each table: (slots, reserved rectangle, reserved slots, scratch slots, final source vectors)")
    for n,move in product((32,36,40),(True,False)):
        print(n, "move" if move else "plain", [check(n,j,move) for j in range(3)])
