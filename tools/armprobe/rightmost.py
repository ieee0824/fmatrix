"""Three independent probes of placement, short octets and cross-row reuse."""
from array import array
from itertools import combinations
from random import Random
import struct

if __package__:
    from . import base8, right_corpus as corpus
else:
    import base8
    import right_corpus as corpus

pc, o = corpus.pc, base8.o
FLAG = 4096
NAMES = ("words-8", "base-8", "paired-8", "right-paired-8")
INFO, PHASES, BASE = base8.INFO, base8.PHASES, base8.BASE
SUITES = base8.SUITES | {"redesign": 12, "heldout": len(corpus.FILES)}


def columns(slot):
    j = 4*(slot//2) + slot % 2
    return j, j+2


def write(row, u, bias=0):
    j, h = columns(u)
    row[j] = ((71*u+7+2*bias) % 256-128) | 1
    row[h] = ((97*u+4-2*bias) % 256-128) | 1


def group(g):
    return (g, g+16, g+32, g+48, 128+g if g < 8 else 239+g,
            g+199, g+215, g+231)


def crossing(name, k, dense=0, loose=0, different=False):
    # Pair one of the first eight supports with one of the second
    # eight. Every union can be partitioned into two short groups,
    # but the first eight in sorted order leave an invalid suffix.
    a = array("b", [0])*(64*k)
    for i in range(64):
        for h in range(0, k, 8192):
            row = memoryview(a)[i*k+h:(i+1)*k]
            for g in (i//8, 8+i%8):
                for u in group(g):
                    write(row, u, i if different else 0)
            for first, end in ((76, 116), (152, 184))[:dense]:
                for u in range(first, end):
                    write(row, u)
            for j in range(loose):
                write(row, 630+83*j)
    return pc.Problem(name, 64, k, 4, a, array("b", Random(k+8805).randbytes(k*4)))


def reordered(nested, interleave):
    # Every inner permutation moves complete pairs in both A and B.
    # The nested family has a Hamming-minimum path of adjacent rows.
    # The two-group family has many reusable sums but row differences
    # between distinct rows do not shorten their supports.
    if nested:
        family, groups, step = "nested", 128, 4
        rows = [range(t+1) for t in range(groups)]
    else:
        family, groups, step = "unions", 32, 4
        rows = list(combinations(range(groups), 2))
    k = groups*8*step*2
    m = len(rows)
    a = array("b", [0])*(m*k)
    src = array("b", Random(k+3325).randbytes(k*4))
    b = src[:]
    for g in range(groups):
        for j in range(8):
            u = step*(g*8+j)
            v = step*(groups*j+g) if interleave else u
            for x, y in zip(columns(u), columns(v), strict=True):
                b[4*y:4*y+4] = src[4*x:4*x+4]
    for i, row in enumerate(rows):
        for g in row:
            for j in range(8):
                v = step*((groups*j+g) if interleave else (8*g+j))
                for t in columns(v):
                    a[i*k+t] = 1
    name = family + ("-spread" if interleave else "-near")
    return pc.Problem(name, m, k, 4, a, b)


def problems(suite):
    if suite == "heldout":
        for name in corpus.FILES:
            yield corpus.problem(name)
    elif suite == "redesign":
        yield crossing("crossed", 512)
        yield crossing("crossed-distinct", 512, different=True)
        yield crossing("crossed-one-run", 512, dense=1)
        yield crossing("crossed-two-runs", 512, dense=2)
        yield crossing("crossed-short-tail", 8192, loose=7)
        yield crossing("crossed-absolute", 8192, loose=8)
        yield crossing("crossed-absolute-tail", 8192, dense=1, loose=13)
        yield crossing("crossed-three-segments", 24576, dense=2, loose=16)
        for nested in (False, True):
            for interleave in (False, True):
                yield reordered(nested, interleave)
    else:
        raise ValueError("unknown suite")


def series(suite):
    if suite in base8.SUITES:
        return base8.series(suite)
    data, meta = bytearray(32), []
    for p in problems(suite):
        packet, inputs, answer = pc.frame(p)
        data.extend(packet)
        meta.append(dict(suite=suite, case=p.case, m=p.m, k=p.k, n=p.n,
                         nnz=len(p.a)-p.a.count(0), inputs=inputs, answer=answer))
    o.require(len(meta) == SUITES[suite] and len(data) <= 96 << 20, "invalid series")
    if suite == "redesign":
        for near, far in (meta[-4:-2], meta[-2:]):
            o.require(near["nnz"] == far["nnz"] and near["inputs"] != far["inputs"] and
                      near["answer"] == far["answer"], "permutation did not preserve product")
    struct.pack_into("<4I", data, 0, pc.MAGIC, len(data), len(meta), FLAG)
    return data, meta


if __name__ == "__main__":
    o.main(SUITES, series, names=NAMES, info=INFO, flag=FLAG)
