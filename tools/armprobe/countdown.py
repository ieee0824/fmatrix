"""Compare the packed suffix with a signed countdown and ordinary words."""
from array import array
import struct

if __package__:
    from . import rightmost as previous
else:
    import rightmost as previous

o, pc = previous.o, previous.pc
FLAG = 8192
NAMES = ("words-8", "paired-8", "raw-8", "walk-8")
INFO = previous.INFO+("tail4",)
PHASES, BASE = previous.PHASES, previous.BASE
SUITES = previous.SUITES | {"countedge": 117}


def max_loose():
    return ([256*i+8*j for i in range(15) for j in range(7)] +
            [3840, 3904, 3912, 3920] + [4032+8*j for j in range(7)])


def series(suite):
    if suite != "countedge":
        return previous.series(suite)
    m, k, n = 3, 8192, 4
    data = bytearray(32)
    loose = max_loose()
    meta = []
    b = array("b", [93*i % 256-128 for i in range(k*n)])
    for count in range(len(loose)+1):
        a = array("b", [0])*(m*k)
        # Two rows with no short group. A third has two full short
        # groups, so even count zero keeps the product nonempty.
        for i, slots in enumerate((loose[:count], loose[len(loose)-count:],
                                   [37+32*j for j in range(16)])):
            row = memoryview(a)[i*k:(i+1)*k]
            for u in slots:
                previous.write(row, u, count)
        case = f"countedge-{count:03d}"
        frame, inputs, answer = pc.frame(pc.Problem(case, m, k, n, a, b))
        data.extend(frame)
        meta.append(dict(suite=suite, case=case, m=m, k=k, n=n, nnz=2*(2*count+16),
                         inputs=inputs, answer=answer))
    struct.pack_into("<4I", data, 0, pc.MAGIC, len(data), len(meta), FLAG)
    return data, meta


if __name__ == "__main__":
    o.main(SUITES, series, names=NAMES, info=INFO, flag=FLAG)
