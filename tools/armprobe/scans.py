"""Follow-up studies for reference directions, wider gaps and changing row bases."""
from array import array
from random import Random
import struct

if __package__:
    from . import contest as c, rightmost as before
else:
    import contest as c
    import rightmost as before

o, pc, BASE, INFO, PHASES = c.o, c.pc, c.BASE, c.INFO, c.PHASES
SUITES = c.SUITES | {"scanedge": 5}
NAMES = ("dense", "csr", "right-paired-8", "gather-paired", "partial", "refpack",
         "scan-forward", "scan-both", "scan-go", "spacing-control", "spacing-min",
         "inline-262", "inline-1030")
FLAG = 524288
REBASE = ("dense", "csr", "right-paired-8", "route-compact", "route-rebase")
REBASE_FLAG = 1048576


def extended(minus, plus):
    # Each class has a distinct pattern in the marker rows. The first
    # two rows have 900 shared columns and the requested changes.
    d = 900+minus+plus
    m, k = 2+d.bit_length(), 4*((d+1)//2)
    a = array("b", [0])*(m*k)
    for u in range(d):
        j, h = before.columns(u)
        for i in range(m):
            if ((i == 0 and u < 900+minus) or (i == 1 and u >= minus)
                    or (i >= 2 and (u+1) >> (i-2) & 1)):
                a[i*k+j], a[i*k+h] = -128, 127
    b = array("b", Random(238389+d).randbytes(4*k))
    return pc.Problem(f"scan-{minus}-{plus}", m, k, 4, a, b)


def boundaries():
    for x, y in ((255, 255), (4, 256), (256, 4)):
        yield extended(x, y)
    p = before.reordered(True, False)
    a = array("b")
    for i in reversed(range(p.m)):
        a.extend(p.a[p.k*i:p.k*(i+1)])
    yield pc.Problem("nested-desc", p.m, p.k, p.n, a, p.b)
    m, k = 13, 64
    a = array("b", [0])*(m*k)
    for i in (2, 3, 8, 9, 10):
        for j in range(0, (i % 5+1)*8, 4):
            a[i*k+j] = -128 if j % 8 else 127
    yield pc.Problem("scan-empty", m, k, 4, a, array("b", Random(148).randbytes(4*k)))


def changing():
    # Keep the one multi-slab member of the first study as a direct
    # control. The last three inputs exercise equal or different bases.
    yield before.crossing("crossed-three-segments", 24576, dense=2, loose=16)
    for change in (False, True):
        m, k = 12, 8192*4
        a = array("b", [0])*(m*k)
        for i in range(m):
            for h in range(4):
                group = (i+(h if change else 0))//3
                base = i*k+h*8192
                for j in range(group*128, group*128+96):
                    a[base+j] = (j*7+h+1) % 127+1
                a[base+7300+i] = -128
        b = array("b", Random(20916).randbytes(4*k))
        yield pc.Problem("tree-change" if change else "tree-fixed", m, k, 4, a, b)
    # The temporary difference crosses INT32_MAX. The two true answers
    # remain in range. The last slab retains a multiple of four columns.
    k = 131068
    a = array("b", [-128])*k+array("b", [127])*(15*8192)+array("b", [-128])*(k-15*8192)
    b = array("b", [-128, 127, -1, 1])*k
    yield pc.Problem("tree-overflow", 2, k, 4, a, b)


def series(suite):
    if suite in c.SUITES:
        return c.series(suite)
    o.require(suite in ("scanedge", "rebase"), "unknown suite")
    rebase = suite == "rebase"
    data, rows = bytearray(32), []
    for p in changing() if rebase else boundaries():
        frame, x, y = pc.frame(p)
        data.extend(frame)
        rows.append(dict(suite=suite, case=p.case, m=p.m, k=p.k, n=p.n,
                         nnz=len(p.a)-p.a.count(0), inputs=x, answer=y))
    o.require(len(rows) == (4 if rebase else 5), "size")
    struct.pack_into("<4I", data, 0, pc.MAGIC, len(data), len(rows), REBASE_FLAG if rebase else FLAG)
    return data, rows


if __name__ == "__main__":
    o.main(SUITES, series, names=NAMES, info=INFO, flag=FLAG, phases=PHASES, traffic=c.traffic)
