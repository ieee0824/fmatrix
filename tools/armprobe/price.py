"""Capacity, array traffic and ARMv6 instruction objectives on identical products."""
from array import array
from itertools import combinations, permutations
from random import Random
import struct

if __package__:
    from . import share
else:
    import share

c, pc = share.c, share.pc
FLAG = 268435456
MENU = ("share-direct", "share-256", "share-traffic", "share-balanced", "share-a32")
NAMES = ("dense", "csr", "ones-or-csr", "words-8", "right-paired-8", "gather-paired", "scan-both",
         "scale-pos", "cut-16", "cut-256", "cut-dp256")+MENU+("share-choice",)
SUITES = share.SUITES | {"conflict": 6, "loopedge": 3}
FAMILY = ((16, 10), (16, 32), (16, 37), (16, 78), (42, 10), (42, 78))


def family(blocks, repeat):
    k = 6*blocks
    rng = Random(8898017+blocks)
    pairs = tuple(combinations(range(6), 2))
    a = array("b")
    for x, y in pairs:
        block = array("b", [0])*6
        block[x] = block[y] = 1
        a.extend(block*(blocks*repeat))
    for i in range(blocks-1):
        for left, right in permutations(pairs, 2):
            row = array("b", [0])*k
            for j in left:
                row[i*6+j] = 1
            for j in right:
                row[(i+1)*6+j] = 1
            a.extend(row*3)
    return pc.Problem(f"conflict-{k}-{repeat}", len(a)//k, k, 4, a, array("b", rng.randbytes(4*k)))


def problems(suite):
    if suite == "conflict":
        for n, f in FAMILY:
            yield family(n, f)
    elif suite == "loopedge":
        for count in (111, 112, 113):
            a = array("b", [1, 1, 0, 0])*count
            b = array("b", [-128, 127, -1, 0])*4
            yield pc.Problem("loop-"+str(count), count, 4, 4, a, b)


def series(suite):
    if suite in share.SUITES:
        return share.series(suite)
    data, meta = bytearray(32), []
    for p in problems(suite):
        frame, x, y = pc.frame(p)
        data.extend(frame)
        meta.append(dict(suite=suite, case=p.case, m=p.m, k=p.k, n=4, nnz=len(p.a)-p.a.count(0),
                         inputs=x, answer=y))
    c.o.require(len(meta) == SUITES[suite], "wrong price series")
    struct.pack_into("<4I", data, 0, pc.MAGIC, len(data), len(meta), FLAG)
    return data, meta


if __name__ == "__main__":
    c.o.main(SUITES, series, names=NAMES, info=c.INFO, flag=FLAG, phases=c.PHASES, traffic=c.traffic)
