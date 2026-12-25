"""Signed one-value rows and equal-product quartet-population controls."""
from array import array
from random import Random
import struct

if __package__:
    from . import joint
else:
    import joint

c, pc = joint.c, joint.pc
FLAG = 8388608
NAMES = joint.NAMES[:12]+("joint-mode", "joint-exact", "scale-pos", "scale-lut", "scale-gpr")
SUITES = {"prior6": 6, "heldout": 4, "freshgraph": 3, "occupancy": 12, "scaleedge": 3}


def mapping(size):
    # Four disjoint 12-element supports on 64 columns. Map each support
    # to 12 / size quartets of exactly 'size' occupied positions.
    ordered = []
    for label in range(4):
        for i in range(12):
            if size == 1:
                dest = 4*i+label
            elif size == 2:
                dest = 4*(6*(label//2)+i//2)+2*(label%2)+i%2
            else:
                dest = 4*((12//size)*label+i//size)+i%size
            ordered.append(dest)
    order = ordered+sorted(set(range(64))-set(ordered))
    c.o.require(sorted(order) == list(range(64)), "not a permutation")
    return order


def population():
    m, k = 128, 4096
    rng = Random(607199)
    ref = array("b", rng.randbytes(k*4))
    labels = [rng.randrange(4) for _ in range(m*k//64)]
    values = [-128, 127]+[joint.raw.signed_nonzero(rng) for _ in range(m-2)]
    for mode in ("positive", "negative", "varying"):
        for size in range(1, 5):
            order = mapping(size)
            a = array("b", [0])*(m*k)
            b = array("b", [0])*(k*4)
            for t in range(0, k, 64):
                for j, target in enumerate(order):
                    z, w = 4*(t+target), 4*(t+j)
                    b[z:z+4] = ref[w:w+4]
            for pos, label in enumerate(labels):
                v = values[pos*64//k] if mode == "varying" else (1 if mode == "positive" else -1)
                for j in order[12*label:12*label+12]:
                    a[pos*64+j] = v
            yield pc.Problem(f"pop-{size}-{mode}", m, k, 4, a, b)


def edges():
    k = 64
    a = array("b", (v if (j//4) >> (j%4) & 1 else 0
                    for v in range(-128, 128) for j in range(k)))
    yield pc.Problem("scale-bytes", 256, k, 4, a, array("b", Random(1401).randbytes(4*k)))
    for k in (16384, 16388):
        a = array("b")
        for i, v in enumerate((1, -1, -128, 127, 0, 17, 93)):
            a.extend(v if (i in (2, 3) or j % (i+3) == 0 or j >= k-4) else 0 for j in range(k))
        b = array("b", [-128, 127, 1, -1])*k
        yield pc.Problem("scale-k"+str(k), 7, k, 4, a, b)


def series(suite):
    if suite in ("prior6", "heldout", "freshgraph"):
        data, meta = joint.raw.series("public" if suite == "prior6" else suite)
        for r in meta:
            r["suite"] = suite
        return data, meta
    data, meta = bytearray(32), []
    for p in {"occupancy": population, "scaleedge": edges}[suite]():
        frame, x, y = pc.frame(p)
        data.extend(frame)
        meta.append(dict(suite=suite, case=p.case, m=p.m, k=p.k, n=4, nnz=len(p.a)-p.a.count(0),
                         inputs=x, answer=y))
    c.o.require(len(meta) == SUITES[suite], "incorrect scale series")
    if suite == "occupancy":
        for i in range(0, len(meta), 4):
            group = meta[i:i+4]
            c.o.require(len({r["answer"] for r in group}) == 1 and
                        len({r["inputs"] for r in group}) == 4 and
                        all(r["nnz"] == 128*768 for r in group), "different sparse product")
    struct.pack_into("<4I", data, 0, pc.MAGIC, len(data), len(meta), FLAG)
    return data, meta


if __name__ == "__main__":
    c.o.main(SUITES, series, names=NAMES, info=c.INFO, flag=FLAG, phases=c.PHASES, traffic=c.traffic)
