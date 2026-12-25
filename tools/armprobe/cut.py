"""Variable-width support partitions, fixed widths and incidence controls."""
from array import array
from random import Random
import struct

if __package__:
    from . import scale, cut_sources
else:
    import scale
    import cut_sources

c, pc = scale.c, scale.pc
FLAG = 33554432
CUT = ("cut-inc", "cut-4", "cut-16", "cut-64", "cut-256",
       "cut-dp64", "cut-dp256", "cut-sorted")
NAMES = scale.NAMES+CUT
SUITES = scale.SUITES | {"newhb": 8, "variable": 6, "cutedge": 3, "cutwide": 2}


def variable():
    rng = Random(5130184)
    parts = [7, 31, 17, 73, 13, 59, 47, 9]*6
    m, k = 112, sum(parts)
    masks, start = [], 0
    for width in parts:
        masks.append([rng.sample(range(start, start+width), width//4) for _ in range(6)])
        start += width
    base = [tuple(rng.choice(patterns) for patterns in masks) for _ in range(m)]
    order = list(range(k))
    rng.shuffle(order)
    b = array("b", rng.randbytes(4*k))
    y = array("b", [0])*(k*4)
    for j, target in enumerate(order):
        y[target*4:target*4+4] = b[j*4:j*4+4]
    for mode in ("row", "two", "random"):
        a = array("b", [0])*(m*k)
        x = array("b", [0])*(m*k)
        for i, groups in enumerate(base):
            for q, support in enumerate(groups):
                for j in support:
                    v = i-128
                    if mode == "two" and q % 2:
                        v = i+1
                    if mode == "random":
                        v = scale.joint.raw.signed_nonzero(rng)
                    a[i*k+j] = x[i*k+order[j]] = v
        yield pc.Problem("width-"+mode, m, k, 4, a, b)
        yield pc.Problem("width-"+mode+"-shuffle", m, k, 4, x, y)


def edges():
    # A true empty plan, all signed coefficient bytes and the int16
    # lower endpoint at 256 terms (including nonconsecutive addresses).
    yield next(scale.joint.raw.boundary())
    k = 260
    a = array("b", (v if j % 13 else -3 for v in range(-128, 128) for j in range(k)))
    yield pc.Problem("cut-every-byte", 256, k, 4, a, array("b", Random(451).randbytes(4*k)))
    k = 512
    a = array("b", (v if (i == 2 or j % 2 == i) else 0
                    for i, v in enumerate((127, -128, -128)) for j in range(k)))
    yield pc.Problem("cut-minimum", 3, k, 4, a, array("b", [-128, -1, 0, 127])*k)


def wide():
    for count, k in ((4, 65536), (9, 32768)):
        # A width-4 dictionary with exactly 65,536 entries and another
        # beyond the representable range. Other widths remain valid.
        a = array("b", ((i+1) if (i+1) >> (j % 4) & 1 else 0
                        for i in range(count) for j in range(k)))
        yield pc.Problem("cut-limit-"+str(count), count, k, 4, a,
                         array("b", Random(591007+k).randbytes(4*k)))


def series(suite):
    if suite in scale.SUITES:
        return scale.series(suite)
    data, meta = bytearray(32), []
    inputs = {"newhb": cut_sources.problems, "variable": variable, "cutedge": edges, "cutwide": wide}
    for p in inputs[suite]():
        frame, x, y = pc.frame(p)
        data.extend(frame)
        meta.append(dict(suite=suite, case=p.case, m=p.m, k=p.k, n=4, nnz=len(p.a)-p.a.count(0),
                         inputs=x, answer=y))
    c.o.require(len(meta) == SUITES[suite] and len(data) <= 96 << 20, "wrong support series")
    if suite in ("newhb", "variable"):
        for a, b in zip(meta[::2], meta[1::2], strict=True):
            c.o.require(a["inputs"] != b["inputs"] and a["nnz"] == b["nnz"] and
                        (a["answer"] == b["answer"]) == (suite == "variable"), "bad matched pair")
    struct.pack_into("<4I", data, 0, pc.MAGIC, len(data), len(meta), FLAG)
    return data, meta


if __name__ == "__main__":
    c.o.main(SUITES, series, names=NAMES, info=c.INFO, flag=FLAG, phases=c.PHASES, traffic=c.traffic)
