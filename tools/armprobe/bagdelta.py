"""Hold degree, distinct values and positions fixed but change four-way tails."""
from array import array
from random import Random
import struct

if __package__:
    from . import bag
else:
    import bag


def counts(t):
    copies, rem = divmod(t, 3)
    vals = [3, 3, 3, 7]*copies + ([], [3, 5], [3, 3, 6])[rem]
    return vals+[4]*(12-len(vals))


def series(suite):
    bag.c.o.require(suite == "bagdelta", "unknown tails study")
    data, meta = bytearray(32), []
    m, k = 128, 128
    for t in range(10):
        ns = counts(t)
        bag.c.o.require(len(ns) == 12 and sum(ns) == 48 and sum(x % 4 for x in ns) == 4*t, "tail count")
        rng = Random(744302)
        b = array("b", rng.randbytes(4*k))
        a = array("b", [0])*(m*k)
        vals = [-128, 127, 1, -1, 42, -72, 8, 10, -43, 65, -21, 15]
        word = [v for n, v in zip(ns, vals) for _ in range(n)]
        for i in range(m):
            for pos, v in zip(rng.sample(range(k), 48), word):
                a[i*k+pos] = v
        p = bag.pc.Problem(f"bag-tails-{t}", m, k, 4, a, b)
        frame, x, y = bag.pc.frame(p)
        data.extend(frame)
        meta.append(dict(suite=suite, case=p.case, m=m, k=k, n=4, nnz=m*48, inputs=x, answer=y))
    struct.pack_into("<4I", data, 0, bag.pc.MAGIC, len(data), len(meta), bag.FLAG)
    return data, meta


if __name__ == "__main__":
    bag.c.o.main({"bagdelta": 10}, series, names=bag.NAMES, info=bag.c.INFO,
                 flag=bag.FLAG, phases=bag.c.PHASES, traffic=bag.c.traffic)
