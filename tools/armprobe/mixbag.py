"""A direct comparison of inline, single-stream and partial plans."""
from array import array
from random import Random
import struct

if __package__:
    from . import bag, digit_sources
else:
    import bag
    import digit_sources


FLAG = bag.FLAG | 2
c, pc = bag.c, bag.pc
MIX = ("mix-inline", "mix-literal", "mix-steps", "mix-split", "mix-bytes")
NAMES = bag.NAMES[:8]+("bag-sorted", "bag-runs")+MIX
SUITES = {"mixedges": 4, "ucifeat": 6} | bag.SUITES


def stress():
    for label, k, shapes in (
        ("one", 260, [(n,) for n in range(261)]),
        ("tails", 32, [(a, 1, 1, 1) for a in range(1, 29)]+[(a, 2, 1) for a in range(1, 26)]),
        ("limit", 1540, [(1,)*252+(n-252,) for n in (1279, 1280, 1281, 1536)]+
         [(6,)*210+(n-1260,) for n in (1279, 1280, 1281)]+[(256, 257, 513, 1, 2)]),
        ("upper", 65536, [(256,)*254+(512,), (257,)*254+(255,), (65282,)+(1,)*254])):
        a = array("b")
        rng = Random(7000503+k)
        for i, counts in enumerate(shapes):
            base = array("b", [0])*k
            offset = 0
            for j, count in enumerate(counts):
                v = ((i+j+127) % 255)+1
                v = v if v < 128 else v-256
                base[offset:offset+count] = array("b", [v])*count
                offset += count
            c.o.require(len(base) == k and offset <= k, "coefficient counts exceed k")
            for _ in range(1+(i%3)):
                rng.shuffle(base)
                a.extend(base)
        b = array("b", [-128, 127, 0, -1])*k
        if label == "tails":
            b = array("b", rng.randbytes(4*k))
        yield pc.Problem("mix-"+label, len(a)//k, k, 4, a, b)


def series(suite):
    if suite in bag.SUITES:
        return bag.series(suite)
    data, meta = bytearray(32), []
    for p in stress() if suite == "mixedges" else digit_sources.problems():
        frame, x, y = pc.frame(p)
        data.extend(frame)
        meta.append(dict(suite=suite, case=p.case, m=p.m, k=p.k, n=4, nnz=len(p.a)-p.a.count(0),
                         inputs=x, answer=y))
    c.o.require(len(meta) == SUITES[suite], "wrong mixed series")
    struct.pack_into("<4I", data, 0, pc.MAGIC, len(data), len(meta), FLAG)
    return data, meta


if __name__ == "__main__":
    c.o.main(SUITES, series, names=NAMES, info=c.INFO, flag=FLAG, phases=c.PHASES, traffic=c.traffic)
