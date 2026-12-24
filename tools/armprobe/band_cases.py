"""Controlled supports and an independent quadratic row-partition oracle."""
from dataclasses import dataclass
import random
import struct

if __package__:
    from . import layout_cases as cases, layout
else:
    import layout_cases as cases
    import layout

BAND = 1 << 15
MODES = ("optimal", "all", "4", "16", "64")
SUITES = ("tails", "permutation", "groups", "unrelated", "density", "images", "rectangle")
CSR_SUITES = SUITES + ("partials", "csr_edges")
CSR_META = ["segments", "nonempty", "octets", "tail_items"]
CONTROLS = (7, cases.MASK_START, cases.MASK_START+1, cases.MASK_START+3)
BLOCK = 64


@dataclass(frozen=True)
class Geometry:
    count: int
    shared: int
    stored: int
    peak: int
    zeros: int
    empty_rows: int


def price(signed):
    return (128, 147, 77) if signed else (128, 114, 78)


def occupancy(p):
    # Each nonzero contributes just one bit per byte, independent of magnitude.
    return [int.from_bytes(bytes(bool(v) for v in p.left[i:i+p.k]), "little")
            for i in range(0, len(p.left), p.k)]


def reference(rows, mode, signed):
    """No last-occurrence data, deques, or upper bound on candidate heights."""
    m = len(rows)
    pieces = []
    if mode == "optimal":
        base, scale, slope = price(signed)
        dp = [0]
        history = [None]
        for end in range(1, m+1):
            prev = 0
            best = None
            for start in range(end-1, -1, -1):
                prev |= rows[start]
                w = (prev.bit_count()+63)//64
                candidate = (dp[start]+base+scale*w+slope*w*(end-start), w, start)
                if best is None or candidate < best:
                    best = candidate
            dp.append(best[0])
            history.append(best[1:])
        while m:
            w, start = history[m]
            pieces.append((w, m-start))
            m = start
    else:
        height = m if mode == "all" else int(mode)
        for start in range(0, m, height):
            columns = 0
            for r in rows[start:start+height]:
                columns |= r
            pieces.append(((columns.bit_count()+63)//64, min(m-start, height)))
    return Geometry(len(pieces), sum(w for w, _ in pieces), sum(w*h for w, h in pieces),
                    max(w for w, _ in pieces), sum(not w for w, _ in pieces),
                    sum(h for w, h in pieces if not w))


def methods(signed, csr=False):
    controls = CONTROLS + ((6, cases.MASK_START+2) if signed else ())
    if csr:
        controls += (cases.MASK_START+4,)
    return controls + tuple(BAND+2*j+sign for j in range(len(MODES)) for sign in range(1+signed))


def geom(c, rows):
    return reference(rows, MODES[(c-BAND)//2], bool(c & 1))


def configuration(c, meta, shapes, arena):
    if c < BAND:
        conf, size = layout.configuration(c, meta)
        g = Geometry(0, 0, 0, 0, 0, 0)
    else:
        g = shapes[meta["case"], c]
        narrow = c & 1
        extra = (28 if narrow else 31) if g.stored else 0
        retained = 8*g.count+256*g.shared+(32 if narrow else 64)*g.stored+extra
        if arena < retained:
            raise ValueError("arena smaller than owned arrays")
        size = (retained, 128*g.peak, g.count, g.shared, g.stored, arena)
        conf = dict(layout=("band4-" if narrow else "band8-")+MODES[(c-BAND)//2],
                    skip=1, offset=0, right_offset=0)
    conf.update(g.__dict__)
    return conf, size


def locally_shared(height, noise=0, m=192, k=2048):
    rng = random.Random(148901+k+23*height)
    x = [rng.randrange(-128, 128) for _ in range(k)]
    a = []
    for i in range(m):
        if i % height == 0:
            chosen = rng.sample(range(k), k//8)
        row = [0]*k
        for j in chosen:
            row[j] = rng.randrange(-7, 8) or -8
        for p in rng.sample(chosen, noise):
            while (j := rng.randrange(k)) in chosen or row[j]:
                pass
            row[j], row[p] = row[p], 0
        a.extend(row)
    return cases.Problem(f"group-{height:03}-swap-{noise:03}", m, k, a, x)


def problems(suite):
    if suite == "csr_edges":
        for k in (7, 8, 9, 31, 32, 33, 65535, 65536, 65537, 131071):
            p = cases.full(19, k)
            p.name = f"csr-{k:06}"
            p.left = [0]*(p.m*k)
            for i in range(1, p.m):
                for start in range(0, k, 65536):
                    stop = min(start+65536, k)
                    n = min(i-1, stop-start)
                    for j in range(stop-n, stop):
                        p.left[i*k+j] = ((j*7+i*3) % 15-7) or -8
            yield p
    elif suite == "tails":
        for k in (1, 65, 127, 2049, 65537):
            p = cases.full(9, k)
            p.left[:4*k] = [0]*(4*k)
            p.left[4*k:7*k] = [0]*(3*k)
            p.left[-1] = -8
            yield p
        yield cases.Problem("zeros", 17, 96, [0]*(17*96), [-128]*96)
        yield cases.Problem("full-range", 23, 129,
                            [-128 if j % 64 < 32 else -113 for j in range(23*129)], [-128]*129)
    elif suite == "groups":
        for h in (1, 2, 4, 8, 12, 16, 24, 32, 48, 64, 96, 192):
            yield locally_shared(h)
    elif suite == "unrelated":
        for noise in (1, 2, 4, 8, 16, 32, 64, 128, 256):
            yield locally_shared(16, noise)
    elif suite == "rectangle":
        for m, k in ((2048, 64), (256, 256), (1024, 1024), (256, 4096), (64, 16384), (19, 65539)):
            yield cases.full(m, k)
    elif suite == "density":
        for n in (1, 4, 8, 16, 24, 32):
            yield cases.density(n)
    else:
        yield from cases.problems(suite)


def series(suite, csr=False):
    packet, tests, shapes = bytearray(32), [], {}
    for p in problems(suite):
        p.codes = methods(int(min(p.left) >= -8 and max(p.left) <= 7), csr)
        encoded, meta = p.encode(True, True)
        rows = occupancy(p)
        if csr:
            counts = [(v >> (8*j) & ((1 << (8*min(p.k-j, 65536)))-1)).bit_count()
                      for v in rows for j in range(0, p.k, 65536)]
            meta.update(segments=len(counts), nonempty=sum(bool(n) for n in counts),
                        octets=sum(n//8 for n in counts), tail_items=sum(n % 8 for n in counts))
        for c in p.codes:
            if c >= BAND:
                shapes[p.name, c] = geom(c, rows)
        tests.append((dict(suite=suite, **meta), p.codes))
        packet += encoded
    if len(packet) > 96 << 20:
        raise ValueError("packet too large")
    struct.pack_into("<4I", packet, 0, cases.INDEX_MAGIC, len(packet), len(tests), 0)
    return packet, tests, shapes
