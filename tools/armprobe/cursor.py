"""Same header and arithmetic order with one halfword index stream."""
from array import array
from random import Random
import struct

if __package__:
    from . import guard
else:
    import guard

c, pc = guard.c, guard.pc
FLAG = 2147483656
COMMON = ("dense", "csr", "ones-or-csr", "scale-pos", "right-paired-8", "share-direct", "prune-choice",
          "cursor-merge")
NAMES = COMMON+("cursor-reg", "cursor-reg-raw")
SUITES = {"cursoredge": 5} | {s: v for s, v in guard.SUITES.items() if s != "guardedge"}


def problems():
    def lengths(label, k, sizes):
        a = array("b", [0])*(k*len(sizes))
        for i, n in enumerate(sizes):
            a[(i+1)*k-n:(i+1)*k] = array("b", [-128 if i % 2 == 0 else 127])*n
        b = array("b", Random(93851+k).randbytes(4*k))
        return pc.Problem("cursor-"+label, len(sizes), k, 4, a, b)

    yield lengths("tail", 272, (*range(9), *range(250, 261)))
    yield lengths("long", 8200, (4093, 4094, 4095, 4096, 8188, 8189))
    p = lengths("endpoint", 65536, (65536,))
    yield pc.Problem(p.case, p.m, p.k, 4, p.a, array("b", [-128])*(4*p.k))
    # Shared prefixes, then a variable number of direct positions and
    # interspersed empty rows. Opposite sign in a second virtual row.
    for label, m, k, width in [("alternating", 768, 512, 32), ("mixed", 24, 8704, 512)]:
        rng = Random(93853+k)
        a = array("b", [0])*(k*m)
        for i in range(m):
            if i % 8 == 7:
                continue
            v = -128 if i % 2 == 0 else 127
            start = i*k
            a[start:start+width] = array("b", [v])*width
            if i % 4:
                n = 1+i % 9 if k == 512 else 4093+i % 6
                for j in rng.sample(range(width, k-4), n):
                    a[start+j] = v
            if i % 3:
                a[start+k-1] = -19
        yield pc.Problem("cursor-"+label, m, k, 4, a, array("b", rng.randbytes(4*k)))


def series(suite):
    if suite in guard.SUITES:
        return guard.series(suite)
    data, meta = bytearray(32), []
    for p in problems():
        frame, x, y = pc.frame(p)
        data.extend(frame)
        meta.append(dict(suite=suite, case=p.case, m=p.m, k=p.k, n=4, nnz=len(p.a)-p.a.count(0),
                         inputs=x, answer=y))
    c.o.require(len(meta) == SUITES[suite], "wrong cursor series")
    struct.pack_into("<4I", data, 0, pc.MAGIC, len(data), len(meta), FLAG)
    return data, meta


if __name__ == "__main__":
    c.o.main(SUITES, series, names=NAMES, info=c.INFO, flag=FLAG, phases=c.PHASES, traffic=c.traffic)
