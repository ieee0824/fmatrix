"""Signed m x k by k x 4 products and exact storage oracles."""
import hashlib
import random
import struct

if __package__:
    from . import shared_cases as sc
else:
    import shared_cases as sc


MAGIC = 0x31503442
BASES = ("dense", "csr", "near1", "near2", "shared")
NAMES = tuple(f"{stem}-{name}" for stem in ("one", "four") for name in BASES)+("four-direct",)
OFFSETS = NAMES+("four-tight", "four-index", "four-offset1", "four-offset2", "four-offsetshared")
EXTRAS = ("offset1", "offset2")
TOTALS = {"tiny": 15, "wide": 9, "nested": 12, "duplicates": 12, "random": 6, "density": 6,
          "images": 3, "remapped": 3, "shapes": 6, "reuse": 7}


def problems(suite):
    if suite == "tiny":
        for k in (1, 2, 3, 4, 5, 7, 8, 9, 15, 31, 63, 64, 65):
            yield sc.lc.full(13, k)
        yield sc.lc.Problem("all-zero", 9, 127, [0]*(9*127), [-128]*127)
        yield sc.lc.Problem("one-at-end", 9, 13, ([0]*12+[-128])*9, [127]*13)
    elif suite == "wide":
        for k in (8191, 8192, 8193, 16384, 16385, 32769, 65536, 65537, 131071):
            p = sc.lc.full(5, k)
            p.left[:k] = [-128]*k
            p.left[k:2*k] = [0]*k
            p.left[2*k:3*k] = [0]*(k-1)+[127]
            p.left[3*k:4*k] = [v if j % 7 == 0 else 0 for j, v in enumerate(p.left[3*k:4*k])]
            p.right = [-128]*k
            yield p
    elif suite == "shapes":
        for m, k in ((1024, 96), (320, 96), (96, 320), (512, 512), (256, 2048), (32, 8192)):
            yield sc.lc.full(m, k)
    elif suite == "reuse":
        for m in (1, 2, 4, 8, 16, 64, 512):
            yield sc.bc.distance(m, 1)
    else:
        yield from sc.problems(suite)


def vectors(p):
    rnd = random.Random(48918+p.m*53+p.k)
    at = list(range(p.k))
    if p.name.endswith("-shuffle"):
        random.Random(6759+p.k+13*p.m).shuffle(at)
    cols = [p.right]
    for _ in range(3):
        values = [rnd.randrange(-128, 128) for j in range(p.k)]
        cols.append([values[j] for j in at])
    return cols


def encode(p, offsets=False):
    cols = vectors(p)
    a = struct.pack(f"<{len(p.left)}b", *p.left)
    bt = b"".join(struct.pack(f"<{p.k}b", *col) for col in cols)
    raw = bytes(v & 255 for row in zip(*cols, strict=True) for v in row)
    answer = []
    for i in range(0, len(p.left), p.k):
        row = p.left[i:i+p.k]
        for x in cols:
            answer.append(sum(w*v for w, v in zip(row, x, strict=True)))
    y = struct.pack(f"<{len(answer)}i", *answer)
    packet = bytearray(32)
    for data in (a, raw, bt, y):
        packet += data
        packet += bytes((-len(packet)) % 32)
    struct.pack_into("<4I", packet, 0, len(packet), p.m, p.k, int(offsets))
    rows = sc.support(p)
    near1, near2 = (sc.bc.matching(p, r).records for r in (1, 2))
    shared = sc.reference(rows, "refine")
    info = dict(case=p.name, m=p.m, k=p.k, nnz=len(a)-a.count(0),
                active=len(set().union(*rows)), near1=near1, near2=near2, shared=shared.records,
                inputs=hashlib.sha256(a+raw).hexdigest(), answer=hashlib.sha256(y).hexdigest())
    if offsets:
        info.update({key: sc.bc.matching(p, i, 4096).records for i, key in enumerate(EXTRAS, 1)})
    return packet, info


def series(suite, offsets=False):
    payload = bytearray(32)
    tests = []
    for p in problems(suite):
        encoded, info = encode(p, offsets)
        tests.append(dict(suite=suite, **info))
        payload += encoded
    if len(tests) != TOTALS[suite] or len(payload) > 96 << 20:
        raise ValueError("case count or packet size")
    struct.pack_into("<4I", payload, 0, MAGIC, len(payload), len(tests), 0)
    return payload, tests


def sizes(name, meta):
    scale = 1 if name.startswith("one-") else 4
    kind = name.split("-")[1]
    m, k = meta["m"], meta["k"]
    if kind in ("dense", "tight"):
        unit = 64 if kind == "dense" else 16
        stride = ((k+unit-1)//unit)*unit
        return m*stride, 2*stride*scale, 0
    if kind == "index":
        count = meta["nnz"]
        return 4*(count+m*((k+8191)//8192)), 8*k if count else 0, count
    if kind in EXTRAS:
        span = 4096//int(kind[-1])
        count = meta[kind]
        return 4*(count+m*((k+span-1)//span)), 16*k*int(kind[-1]) if count else 0, count
    if kind == "csr":
        count = meta["nnz"]
        size = 4*(count+m*((k+65535)//65536))
        return size, 0, count
    if kind in ("shared", "offsetshared"):
        slots = (meta["active"]+1)//2
        count = meta["shared"]
        unit = 16384 if kind == "shared" else 4096
        size = 8*slots+4*(count+m*((slots+unit-1)//unit))
        return size, 4*slots*scale, count
    radius = 2 if kind == "near2" else 1
    count = meta[f"near{radius}"]
    span = 16384//radius
    size = 4*(count+m*((k+span-1)//span))
    work = 0 if kind == "direct" or not count else scale*4*k*radius
    return size, work, count
