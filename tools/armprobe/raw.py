"""Compare repeated-value and contiguous-window kernels with no RHS expansion."""
from array import array
from random import Random
import struct

if __package__:
    from . import contest as c, raw_sources, right_corpus
else:
    import contest as c
    import raw_sources
    import right_corpus

pc = c.pc
FLAG = 2097152
NAMES = ("dense", "csr", "ones-or-csr", "words-8", "right-paired-8",
         "gather-paired", "scan-both", "palette",
         "modal-direct", "modal-min", "modal-four", "modal-go",
         "flex-single", "flex-fixed", "flex-four", "flex-run", "flex-go")
SUITES = c.SUITES | {"freshgraph": 3, "revalue": 4, "bursts": 12, "rawedge": 6}


def signed_nonzero(rng):
    v = rng.randrange(1, 256)
    return v if v < 128 else v-256


def revalue():
    for i, name in enumerate(sorted(right_corpus.FILES)):
        p = right_corpus.problem(name)
        rng = Random(101322+i)
        for j, v in enumerate(p.a):
            if v:
                p.a[j] = signed_nonzero(rng)
        yield pc.Problem("random-"+name, p.m, p.k, 4, p.a, p.b)


def bursts():
    m, k = 257, 4096
    for width in (4, 8, 16, 64):
        rng = Random(21390+width)
        b = array("b", rng.randbytes(4*k))
        a = array("b", [0])*(m*k)
        for i in range(m):
            for t in range(0, k, 4*width):
                first = i*k+t+4*rng.randrange(3*width//4)
                for j in range(first, first+width):
                    a[j] = signed_nonzero(rng)
        yield pc.Problem(f"burst-{width}-aligned", m, k, 4, a, b)
        for label in ("shift", "scatter"):
            order = list(range(k))
            if label == "shift":
                order = order[1:]+order[:1]
            else:
                rng.shuffle(order)
            u = array("b", [0])*(m*k)
            v = array("b", [0])*(4*k)
            for j, target in enumerate(order):
                v[target*4:target*4+4] = b[j*4:j*4+4]
            for i in range(0, m*k, k):
                for j, target in enumerate(order):
                    u[i+target] = a[i+j]
            yield pc.Problem(f"burst-{width}-{label}", m, k, 4, u, v)


def boundary():
    def item(case, k, rows):
        a = array("b")
        for row in rows:
            c.o.require(len(row) == k, "bad edge width")
            a.extend(row)
        b = array("b", [-128, 127, -1, 1])*k
        if case in ("edge-shift", "edge-cell"):
            b = array("b", Random(310+k).randbytes(4*k))
        return pc.Problem("raw-"+case, len(a)//k, k, 4, a, b)

    yield item("empty", 20, [[0]*20]*23)
    yield item("edge-cell", 4, [[(-128 if j%2 else 127) if mask >> j & 1 else 0
                                for j in range(4)] for mask in range(16)])
    yield item("edge-shift", 260, [[(v if j < 128 else 0) if j < 259 else -v for j in range(260)]
                                   for v in (1, -1, 127, -127)] +
               [[-128 if 4 < j < 12 or 252 < j < 260 else 0 for j in range(260)]])
    k = 65536
    yield item("ones", k, ([1]*n+[0]*(k-n) for n in (0, 1, 3, 4, 255, 256, 257, 65535, 65536)))
    yield item("arcs", k, ([-128]*n+[0]*(k-1-n)+[127]
                            for n in (127, 128, 129, 32767, 32768, 32769, 65535)))
    k = 131068
    yield item("wide", k, [[-128]*k, [127]*k, [0]*65531+[1]*9+[0]*(k-65540)])


EXTRA = {"freshgraph": raw_sources.graphs, "revalue": revalue, "bursts": bursts, "rawedge": boundary}


def series(suite):
    if suite in c.SUITES:
        return c.series(suite)
    data, meta = bytearray(32), []
    for p in EXTRA[suite]():
        frame, x, y = pc.frame(p)
        data.extend(frame)
        meta.append(dict(suite=suite, case=p.case, m=p.m, k=p.k, n=4, nnz=len(p.a)-p.a.count(0),
                         inputs=x, answer=y))
    c.o.require(len(meta) == SUITES[suite] and len(data) <= 96 << 20, "incorrect new series")
    if suite == "bursts":
        for i in range(0, len(meta), 3):
            trio = meta[i:i+3]
            c.o.require(len({r["answer"] for r in trio}) == 1 and
                        all(r["nnz"]*4 == r["m"]*r["k"] for r in trio),
                        "column permutation changed the product")
    struct.pack_into("<4I", data, 0, pc.MAGIC, len(data), len(meta), FLAG)
    return data, meta


if __name__ == "__main__":
    c.o.main(SUITES, series, names=NAMES, info=c.INFO, flag=FLAG, phases=c.PHASES, traffic=c.traffic)
