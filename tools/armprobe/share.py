"""Decide when to read B directly and when to materialize a support sum."""
from array import array
from random import Random
import struct

if __package__:
    from . import cut
else:
    import cut

c, pc = cut.c, cut.pc
FLAG = 67108864
MIX = ("share-direct", "share-4", "share-after", "share-64", "share-256",
       "share-sorted", "share-traffic", "share-ordered-traffic")
NAMES = cut.NAMES+MIX
SUITES = cut.SUITES | {"shareedge": 4}


def cases():
    signs = (-128, 127)
    a = array("b", (v if x == "1" else 0 for bits in ("0110", "0111", "1110", "1111")
                    for v in signs for x in bits))
    yield pc.Problem("share-trap", 8, 4, 4, a, array("b", Random(290).randbytes(16)))
    # Enumerate support cardinalities 1..8 and frequencies 1..13.
    m, k = 13, 8*13*8
    a = array("b", [0])*(m*k)
    for h in range(8):
        for f in range(1, 14):
            start = 8*(13*h+f-1)
            for i in range(f):
                for j in range(h+1):
                    a[i*k+start+j] = signs[(i+h) % 2]
    yield pc.Problem("share-ties", m, k, 4, a, array("b", Random(291).randbytes(4*k)))
    # In the fixed-width comparison exactly 2,047 references,
    # then one extra support overflowing the first header.
    for n in (2047, 2048):
        k = 4*n
        a = array("b", ((i-128) if j % 4 < 2 else 0 for i in range(8) for j in range(k)))
        yield pc.Problem("share-max-"+str(n), 8, k, 4, a, array("b", [-128, 127, 1, -1])*k)


def series(suite):
    if suite in cut.SUITES:
        return cut.series(suite)
    data, meta = bytearray(32), []
    for p in cases():
        frame, x, y = pc.frame(p)
        data.extend(frame)
        meta.append(dict(suite=suite, case=p.case, m=p.m, k=p.k, n=4, nnz=len(p.a)-p.a.count(0),
                         inputs=x, answer=y))
    c.o.require(len(meta) == SUITES[suite], "wrong share series")
    struct.pack_into("<4I", data, 0, pc.MAGIC, len(data), len(meta), FLAG)
    return data, meta


if __name__ == "__main__":
    c.o.main(SUITES, series, names=NAMES, info=c.INFO, flag=FLAG, phases=c.PHASES, traffic=c.traffic)
