"""Check one shared pairing by a second implementation using Python sets."""
from collections import Counter
import random
import struct

if __package__:
    from . import band_cases as bc, layout_cases as lc
else:
    import band_cases as bc
    import layout_cases as lc

SHARED = 1 << 16
ORDERS = ("adjacent", "small", "refine")
SUITES = ("edges", "nested", "duplicates", "random", "groups", "density", "images", "remapped")
TOTALS = dict(zip(SUITES, (15, 12, 12, 6, 12, 6, 3, 3), strict=True))
EXTRA = ["active", "row_bound"]


def methods(signed):
    return bc.methods(signed, True, True) + tuple(SHARED+i for i in range(len(ORDERS)))


def support(p):
    return [{j for j, w in enumerate(p.left[i:i+p.k]) if w}
            for i in range(0, len(p.left), p.k)]


def pairing(rows, order):
    active = set().union(*rows)
    pairs = []

    def take(block):
        seq = sorted(block)
        pairs.extend(zip(seq[::2], seq[1::2]))
        return {seq[-1]} if len(seq) % 2 else set()

    if order == "refine":
        blocks = [active]
        history = []
        for row in sorted(rows, key=len, reverse=True):
            # Touched sets are prepended, so splits are logged in reverse first-use order.
            marked = [(min(t), i, t) for i, s in enumerate(blocks)
                      if len(s) > 1 and 0 < len(t := row & s) < len(s)]
            for _, i, t in sorted(marked, reverse=True):
                history.append(i)
                blocks[i] = blocks[i] - t
                blocks.append(t)
        left = [take(s) for s in blocks]
        # The planner visits columns in index order at the leaves. A
        # pair is emitted when its second member arrives. Preserve its
        # exact slot and parent/child order for later tie breaking.
        pairs.sort(key=lambda pair: pair[1])
        for i in reversed(history):
            child = left.pop()
            if child and left[i]:
                pairs.append((left[i].pop(), child.pop()))
            else:
                left[i] |= child
        active = left[0]
    elif order == "small":
        for row in sorted(rows, key=len):
            s = row & active
            active -= s - take(s)
    elif order != "adjacent":
        raise ValueError(order)
    if tail := take(active):
        pairs.append((tail.pop(), -1))
    return pairs


def reference(rows, order):
    pairs = pairing(rows, order)
    ids = {j: t for t, pair in enumerate(pairs) for j in pair if j != -1}
    if len(ids) != sum(1 for pair in pairs for j in pair if j != -1) or set(ids) != set().union(*rows):
        raise ValueError("pairing coverage")
    n = (len(pairs)+16383)//16384
    lengths = []
    for row in rows:
        hits = Counter(i//16384 for i in {ids[j] for j in row})
        lengths.extend(hits[i] for i in range(n))
    return bc.PairCounts(0, sum(lengths), len(lengths), sum(bool(n) for n in lengths),
                         sum(n//8 for n in lengths), sum(n % 8 for n in lengths))


def configuration(c, meta, shapes, arena):
    if c < SHARED:
        return bc.configuration(c, meta, shapes, arena, True)
    counts = shapes[meta["case"], c]
    slots = (meta["active"]+1)//2
    retained = 8*slots+4*(counts.pieces+counts.records)
    if arena < retained:
        raise ValueError("arena smaller than pair arrays")
    conf = dict(layout="shared-"+ORDERS[c-SHARED], skip=1, offset=0, right_offset=0,
                **bc.Geometry(0, 0, 0, 0, 0, 0).__dict__, **counts.__dict__)
    return conf, (retained, 4*slots, counts.records, 0, 0xffffffff, arena)


def permuted(p):
    seq = list(range(p.k))
    random.Random(6759+p.k+13*p.m).shuffle(seq)
    return lc.Problem(p.name+"-shuffle", p.m, p.k,
                      [p.left[i+j] for i in range(0, len(p.left), p.k) for j in seq],
                      [p.right[j] for j in seq])


def synthetic(kind, param, m=128, k=2048):
    rng = random.Random(73823+param+m+k)
    vector = [rng.randrange(-128, 128) for _ in range(k)]
    a = []
    for i in range(m):
        if kind == "nested":
            # Dyadic blocks within disjoint groups, in interleaved row order.
            width = (k//param) >> ((i//param) % 4)
            start = (i % param)*(k//param)
            start += ((i//(4*param)) % ((k//param)//width))*width
            chosen = range(start, start+width)
        elif kind == "duplicates":
            chosen = [param*j+h for j in rng.sample(range(k//param), k//(8*param))
                      for h in range(param)]
        elif kind == "random":
            chosen = rng.sample(range(k), param)
        else:
            raise ValueError(kind)
        row = [0]*k
        for j in chosen:
            row[j] = rng.randrange(-7, 8) or -8
        a.extend(row)
    return lc.Problem(f"{kind}-{param:04}", m, k, a, vector)


def problems(suite):
    if suite == "edges":
        yield from bc.problems("tails")
        for k in (32766, 32767, 32768, 32769, 65535, 65536, 65537, 131071):
            yield lc.Problem(f"limit-{k:06}", 3, k, [-128]*k + [0]*k + [127]*k, [-128]*k)
    elif suite in ("nested", "duplicates"):
        for v in (1, 2, 4, 8, 16, 32):
            p = synthetic(suite, v)
            yield p
            yield permuted(p)
    elif suite == "random":
        for n in (4, 16, 63, 128, 256, 512):
            yield synthetic(suite, n)
    elif suite == "remapped":
        for p in lc.problems("images"):
            yield permuted(p)
    else:
        yield from bc.problems(suite)


def series(suite):
    return collect(suite, problems(suite), TOTALS[suite])


def collect(suite, items, total, extra=(), plan=None):
    packet, tests, shapes = bytearray(32), [], {}
    for p in items:
        p.codes = methods(int(min(p.left) >= -8 and max(p.left) <= 7)) + extra
        encoded, meta = p.encode(True, True)
        rows = support(p)
        lengths = [sum(1 for j in row if a <= j < a+65536)
                   for row in rows for a in range(0, p.k, 65536)]
        meta.update(segments=len(lengths), nonempty=sum(bool(n) for n in lengths),
                    octets=sum(n//8 for n in lengths), tail_items=sum(n % 8 for n in lengths),
                    active=len(set().union(*rows)), row_bound=sum((len(row)+1)//2 for row in rows))
        bitrows = bc.occupancy(p)
        for c in p.codes:
            if c in extra:
                shapes[p.name, c] = plan(rows, c)
            elif c >= SHARED:
                counts = reference(rows, ORDERS[c-SHARED])
                shapes[p.name, c] = counts
                if suite == "nested" and c > SHARED and counts.records != meta["row_bound"]:
                    raise ValueError("nested bound not attained")
            elif c >= bc.NEAR:
                shapes[p.name, c] = bc.matching(p, c-bc.NEAR)
            elif c >= bc.BAND:
                shapes[p.name, c] = bc.geom(c, bitrows)
        tests.append((dict(suite=suite, **meta), p.codes))
        packet += encoded
    if len(packet) > 96 << 20 or len(tests) != total:
        raise ValueError("packet size or case count")
    struct.pack_into("<4I", packet, 0, lc.INDEX_MAGIC, len(packet), len(tests), 0)
    return packet, tests, shapes
