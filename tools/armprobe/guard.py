"""Shared tables under two per-class no-growth constraints."""
from array import array
from random import Random
import struct

if __package__:
    from . import price
else:
    import price

c, pc = price.c, price.pc
FLAG = 2147483652
NAMES = ("dense", "csr", "ones-or-csr", "words-8", "right-paired-8", "scale-pos")+price.MENU+(
    "prune-choice", "share-guard", "guard-choice")
SUITES = {"guardedge": 12, "guardblocks": 6} | {
    s: price.SUITES[s] for s in ("prior6", "heldout", "freshgraph")}
EDGES = ((2, 5), (2, 6), (2, 7), (3, 4), (4, 3))+tuple((f, 2) for f in range(7, 13))
BLOCKS = ((8, 2), (10, 2), (11, 2), (2, 6), (2, 7))


def problems(suite):
    small = suite == "guardedge"
    copies = 1 if small else 128
    for index, case in enumerate((EDGES if small else BLOCKS)+(None,)):
        f, t = case or (10, 3)
        label = f"{f}x{t}" if case else "recut"
        stride = (t+3) & ~3
        k = stride*copies
        a = array("b", [0])*(f*copies*k)
        for block in range(copies):
            for i in range(f):
                row = block*f+i
                n = t if case or i < 4 else 2
                v = (row*73 % 255)-128
                value = 1 if small else v+int(v >= 0)
                start = row*k+block*stride
                a[start:start+n] = array("b", [value])*n
        b = array("b", Random(2973017+copies*37+index).randbytes(4*k))
        yield pc.Problem(f"guard-{copies}-{label}", copies*f, k, 4, a, b)


def series(suite):
    if suite in price.SUITES:
        return price.series(suite)
    data, meta = bytearray(32), []
    for p in problems(suite):
        frame, x, y = pc.frame(p)
        data.extend(frame)
        meta.append(dict(suite=suite, case=p.case, m=p.m, k=p.k, n=4, nnz=len(p.a)-p.a.count(0),
                         inputs=x, answer=y))
    c.o.require(len(meta) == SUITES[suite], "wrong guard series")
    struct.pack_into("<4I", data, 0, pc.MAGIC, len(data), len(meta), FLAG)
    return data, meta


if __name__ == "__main__":
    c.o.main(SUITES, series, names=NAMES, info=c.INFO, flag=FLAG, phases=c.PHASES, traffic=c.traffic)
