"""Compare mixed coefficient lists and contiguous windows to both constituent formats."""
from array import array
from random import Random
import struct

if __package__:
    from . import raw
else:
    import raw

c, pc = raw.c, raw.pc
FLAG = 4194304
NAMES = raw.NAMES[:8]+("modal-min", "modal-four", "flex-four", "flex-run",
                       "joint-windows", "joint-mode", "joint-rest", "joint-exact", "joint-go")
SUITES = raw.SUITES | {"blends": 9, "jointedge": 4}


def blends():
    m, k = 129, 4096
    for width in (4, 12, 28):
        rng = Random(63597+width)
        a = array("b", [0])*(m*k)
        rhs = array("b", rng.randbytes(4*k))
        sparse = []
        for i in range(m):
            v = raw.signed_nonzero(rng)
            for offset in range(i*k, (i+1)*k, 64):
                start = offset+rng.randrange(3)
                for j in range(start, start+width):
                    a[j] = raw.signed_nonzero(rng)
                start = rng.randrange(start+width+2, offset+35)
                for j in range(start, start+32, 4):
                    a[j] = v
                    sparse.append(j)
        altered = a[:]
        for j in sparse:
            altered[j] = raw.signed_nonzero(rng)
        yield pc.Problem(f"blend-{width}-repeat", m, k, 4, a, rhs)
        yield pc.Problem(f"blend-{width}-random", m, k, 4, altered, rhs)
        order = list(range(k))
        rng.shuffle(order)
        x = array("b", [0])*(m*k)
        y = array("b", [0])*(4*k)
        for j, h in enumerate(order):
            y[h*4:h*4+4] = rhs[j*4:j*4+4]
        for pos in range(0, len(x), k):
            for j, h in enumerate(order):
                x[pos+h] = a[pos+j]
        yield pc.Problem(f"blend-{width}-scatter", m, k, 4, x, y)


def edges():
    def item(name, k, rows):
        a = array("b")
        for row in rows:
            c.o.require(len(row) == k, "width")
            a.extend(row)
        b = array("b", Random(805412+k).randbytes(4*k))
        if name == "two":
            b = array("b", [-128, 127, -128, 127])*k
        return pc.Problem("joint-"+name, len(a)//k, k, 4, a, b)

    # Every operand byte, then the last member of the short group
    # and the first long group. Random signed RHS distinguishes columns.
    k = 1040
    rows = []
    for n in range(1, 258):
        row = [0]*k
        v = (n-1) % 255-128
        for j in range(n):
            row[4*j] = v if v < 0 else v+1
        row[-1] = 7 if row[0] != 7 else -9
        rows.append(row)
    yield item("switch", k, rows)
    k = 65536
    rows = []
    for count in (16639, 16640, 16641, 16642, 21846, 32768):
        row = [0]*k
        for i in range(count):
            row[2*i] = -128
        if count < 32768:
            row[-1] = 127
        rows.append(row)
    yield item("reflection", k, rows)
    rows = []
    for v in (-128, 1, 127):
        row = [0]*k
        for j in range(256):
            row[j*256] = v
        row[-1] = v
        rows.append(row)
    yield item("last", k, rows)
    k = 131068
    rows = []
    for v in (-128, 127):
        row = [0]*k
        for start in range(0, k-31, 32):
            row[start:start+8] = [v]*8
            for j in range(start+10, start+30, 4):
                row[j] = v
            row[start+31] = -9
        row[-4:] = [v]*4
        rows.append(row)
    yield item("two", k, rows)


def series(suite):
    if suite in raw.SUITES:
        return raw.series(suite)
    data, meta = bytearray(32), []
    for p in {"blends": blends, "jointedge": edges}[suite]():
        frame, x, y = pc.frame(p)
        data.extend(frame)
        meta.append(dict(suite=suite, case=p.case, m=p.m, k=p.k, n=4, nnz=len(p.a)-p.a.count(0),
                         inputs=x, answer=y))
    c.o.require(len(meta) == SUITES[suite] and len(data) <= 96 << 20, "wrong mixed series")
    if suite == "blends":
        for i in range(0, len(meta), 3):
            a, b, d = meta[i:i+3]
            c.o.require(a["answer"] == d["answer"] and a["inputs"] != d["inputs"] and
                        a["nnz"] == b["nnz"] == d["nnz"], "changed support size or product")
    struct.pack_into("<4I", data, 0, pc.MAGIC, len(data), len(meta), FLAG)
    return data, meta


if __name__ == "__main__":
    c.o.main(SUITES, series, names=NAMES, info=c.INFO, flag=FLAG, phases=c.PHASES, traffic=c.traffic)
