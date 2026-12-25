"""Share coefficients at fixed degree, in sequence order or up to permutation."""
from array import array
from random import Random
import struct

if __package__:
    from . import offers
else:
    import offers

c, pc = offers.c, offers.pc
FLAG = 2147483648
BAGS = ("bag-input", "bag-degree", "bag-sequence", "bag-sorted", "bag-runs")
NAMES = ("dense", "csr", "ones-or-csr", "words-8", "right-paired-8", "scale-pos",
         "modal-min", "share-direct")+BAGS
SUITES = {"bagedge": 3, "bagmix": 6} | offers.SUITES


def edges():
    k = 65536
    a = array("b", [-128])*k
    a.extend([0]*k)
    a.extend([127 if i % 2 == 0 else -1 for i in range(k)])
    yield pc.Problem("bag-max-k", 3, k, 4, a, array("b", [-128, 127, -1, 1])*k)
    a = array("b", [0, -128, 0, 0])*k
    yield pc.Problem("bag-max-m", k, 4, 4, a, array("b", [-128, 127, 0, 1])*4)
    k, rng = 520, Random(90116)
    a = array("b")
    for n in range(k+1):
        for _ in range(2):
            row = array("b", [-128])*n + array("b", [0])*(k-n)
            rng.shuffle(row)
            a.extend(row)
    yield pc.Problem("bag-remainders", len(a)//k, k, 4, a, array("b", [-128, 127, -1, 1])*k)


def mixes():
    # Reuse identical positions and B for each label at a given degree.
    # No two mixed labels are required to have the same result.
    k, m = 768, 1536
    for n, labels in ((4, ("ordered", "permuted")), (40, ("ordered", "permuted", "almost", "random"))):
        word = [-128, 127, 1, -1]*(n//4)
        fixed = Random(733127+n)
        positions = [sorted(fixed.sample(range(k), n)) for _ in range(m)]
        b = array("b", fixed.randbytes(4*k))
        for label in labels:
            rng = Random(4141+n)
            edits = Random(9041+n)
            a = array("b", [0])*(k*m)
            for i, xs in enumerate(positions):
                values = word.copy()
                if label == "random":
                    values = [edits.randrange(1, 256)-128 or -128 for _ in xs]
                elif label != "ordered":
                    rng.shuffle(values)
                if label == "almost":
                    values[edits.randrange(n)] = edits.randrange(2, 127)
                for x, v in zip(xs, values):
                    a[i*k+x] = v
            yield pc.Problem(f"bag-{n}-{label}", m, k, 4, a, b)


def series(suite):
    if suite in offers.SUITES:
        return offers.series(suite)
    data, meta = bytearray(32), []
    for p in edges() if suite == "bagedge" else mixes():
        frame, x, y = pc.frame(p)
        data.extend(frame)
        meta.append(dict(suite=suite, case=p.case, m=p.m, k=p.k, n=4, nnz=len(p.a)-p.a.count(0),
                         inputs=x, answer=y))
    c.o.require(len(meta) == SUITES[suite], "wrong bag series")
    struct.pack_into("<4I", data, 0, pc.MAGIC, len(data), len(meta), FLAG)
    return data, meta


if __name__ == "__main__":
    c.o.main(SUITES, series, names=NAMES, info=c.INFO, flag=FLAG, phases=c.PHASES, traffic=c.traffic)
