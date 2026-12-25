"""Unseen HB matrices, cost trade-offs and paired repeats on prior inputs."""
from array import array
from itertools import combinations, permutations
from random import Random
import struct

if __package__:
    from . import cut_sources, price
else:
    import cut_sources
    import price

c, pc = price.c, price.pc
FLAG = 1073741824
SHARED = price.MENU+("prune-choice",)
EXTRA = ("row-whole", "row-pair", "row-chord", "row-choice", "cap-min", "cap-near")
NAMES = ("dense", "csr", "ones-or-csr", "words-8", "right-paired-8", "scale-pos", "cut-dp256")+SHARED+EXTRA
SUITES = {"offerhb": 10, "frontier": 4} | {
    k: price.SUITES[k] for k in ("prior6", "heldout", "freshgraph", "newhb", "variable")}


def examples():
    for labels, shape in [([("111111", 2), ("111010", 4)], "six"),
                          ([("1111", 5), ("1100", 8), ("0011", 8)], "twenty-one")]:
        k = (len(labels[0][0])+3) & ~3
        a = array("b", (int(v) for bits, count in labels for _ in range(count) for v in bits.ljust(k, "0")))
        yield pc.Problem("budget-"+shape, len(a)//k, k, 4, a, array("b", Random(7442+k).randbytes(4*k)))
    for width, blocks, copies in ((5, 5, 41), (6, 16, 71)):
        n = width*blocks
        k = (n+3) & ~3
        pairs = tuple(combinations(range(width), 2))
        a = array("b")
        row = array("b", [0])*k
        for x, y in pairs:
            for i in range(blocks):
                row[i*width+x] = row[i*width+y] = 1
            a.extend(row*copies)
            for i in range(blocks):
                row[i*width+x] = row[i*width+y] = 0
        for i in range(blocks-1):
            for p, q in permutations(pairs, 2):
                for value in (1, 0):
                    for x in p:
                        row[i*width+x] = value
                    for x in q:
                        row[(i+1)*width+x] = value
                    if value:
                        a.extend(row*3)
        b = array("b", Random(51426+n).randbytes(4*n))
        b.extend([0]*(4*(k-n)))
        yield pc.Problem("budget-"+str(n), len(a)//k, k, 4, a, b)


def series(suite):
    if suite not in ("offerhb", "frontier"):
        return price.series(suite)
    problems = cut_sources.problems(files=cut_sources.OFFERS) if suite == "offerhb" else examples()
    data, meta = bytearray(32), []
    for p in problems:
        frame, x, y = pc.frame(p)
        data.extend(frame)
        meta.append(dict(suite=suite, case=p.case, m=p.m, k=p.k, n=4, nnz=len(p.a)-p.a.count(0),
                         inputs=x, answer=y))
    c.o.require(len(meta) == SUITES[suite], "wrong offers series")
    struct.pack_into("<4I", data, 0, pc.MAGIC, len(data), len(meta), FLAG)
    return data, meta


if __name__ == "__main__":
    c.o.main(SUITES, series, names=NAMES, info=c.INFO, flag=FLAG, phases=c.PHASES, traffic=c.traffic)
