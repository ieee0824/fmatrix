"""Independent suffix tiling of natural four-coefficient cells."""
from collections import Counter
from functools import lru_cache
import struct

if __package__:
    from . import chain_cases as chains
else:
    import chain_cases as chains

pc = chains.pc
PRIOR, DEVELOPMENT = chains.PRIOR, chains.DEVELOPMENT
TOTALS = chains.TOTALS | {"public":DEVELOPMENT["public"], "coverwide":8}
NAMES = chains.NAMES+("local-cover",)


def problems(suite):
    if suite != "coverwide":
        yield from chains.problems(suite)
        return
    # The complete left operand and the occupied weights of each case
    # are larger than 128 KiB. Keep these separate from the original 12.
    for k, total in ((3072,768),(6144,1536)):
        for runs in (8,32):
            p = chains.ci.spread(runs, total, m=257, k=k, n=4, seed=f"big{k}")
            yield p
            yield pc.permute(p)


@lru_cache(maxsize=4096)
def optimum(cells):
    """Leave a zero empty or consume four cells. Adjacent blocks fuse.

    Each state stores (words, intervals) for the suffix depending on
    whether a dense block ends immediately before the current cell.
    """
    if len(cells)%4:
        raise ValueError("unaligned segment")
    ring = [None]*5
    ring[len(cells)%5] = ((0,0),(0,0))
    for i in range(len(cells)-1,-1,-1):
        choices = []
        for inside in (0,1):
            v = []
            if not cells[i] and ring[(i+1)%5][0] is not None:
                v.append(ring[(i+1)%5][0])
            if i+4 <= len(cells):
                rest = ring[(i+4)%5][1]
                if rest is not None:
                    w,h = rest
                    v.append((w+5-inside,h+1-inside))
            choices.append(min(v,default=None))
        ring[i%5] = tuple(choices)
    w,h = ring[0][0]
    return (w-h)//4,h


def cover(p):
    sums = Counter()
    for cells, _ in chains.pieces(p,False):
        d,h = optimum(cells)
        extra = max(0,h-1)
        sums.update(retained_B=4+16*d+4*extra, dense_pairs=8*d, dense_segments=int(h>0),
                    second=int(h>1), extra=extra, loop_insns=54*d+10*extra)
    return dict(sums, records=0, mixed=0)


def series(suite):
    data = bytearray(32)
    tests = []
    for p in problems(suite):
        frame,meta,base = pc.encode(p)
        data.extend(frame)
        all_tables = chains.tables(p,base)
        all_tables["local-cover"] = all_tables["local-chain"] | cover(p)
        tests.append((dict(suite=suite,**meta), all_tables))
    if len(tests)!=(TOTALS | PRIOR | DEVELOPMENT)[suite] or len(data)>96<<20:
        raise ValueError("invalid cover inputs")
    struct.pack_into("<4I",data,0,pc.MAGIC,len(data),len(tests),0)
    return data, tests
