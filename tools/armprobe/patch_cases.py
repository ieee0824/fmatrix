"""Suffix-based offline reference for one dense interval plus sparse exceptions."""
from collections import defaultdict
from functools import lru_cache
import random
import struct

if __package__:
    from . import product_cases as pc
else:
    import product_cases as pc

PATCHES = ("local-patch", "local-patch-bytes", "shared-patch", "shared-patch-bytes")
NAMES = pc.NAMES+PATCHES
TOTALS = {"noise": 12, "islands": 8, **pc.TOTALS}


def price(start, end, outside, small):
    extra = bool(end > start and outside)
    size = 2*(end-start)+4*outside+4*extra
    cost = 54*((end-start)//8)+38*(outside//4)+11*(outside % 4)+12*extra
    return ((size, cost) if small else (cost, size))+(end-start, start, outside)


@lru_cache(maxsize=128)
def solutions(slots, width, step):
    """Reverse the traversal. The full number of occupied slots is already known."""
    padded = 8*((width+7)//8)
    rank = [0]*(padded+1)
    for j in slots:
        rank[j+1] = 1
    for i in range(1, len(rank)):
        rank[i] += rank[i-1]
    total = len(slots)
    result = []
    for small in (False, True):
        best = price(0, 0, total, small)
        if slots:
            lo = (slots[0]//step)*step
            hi = (slots[-1]//step+1)*step
            length = ((hi-lo+7)//8)*8
            start = max(0, hi-length)
            best = min(best, price(start, start+length, 0, small))
            # For each possible start consider ends by the number
            # remaining to the right, grouping by residue modulo four.
            right = [{} for _ in range(8)]
            for i in range(padded-8, -1, -step):
                j = i+8
                tail = total-rank[j]
                order = (16*(j//8)+4*tail, 54*(j//8)+38*(tail//4))
                key = (order if small else order[::-1])+(j,)
                saved = right[j % 8]
                saved[tail % 4] = min(key, saved.get(tail % 4, key))
                for _, _, end in saved.values():
                    best = min(best, price(i, end, rank[i]+total-rank[end], small))
        result.append(best)
    return tuple(result)


def configurations(p):
    q = pc.sc.lc.Problem(p.case, p.m, p.k, p.a, p.b[::p.n])
    rows = pc.sc.support(q)
    pairs = pc.sc.pairing(rows, "refine")
    ids = {j: i for i, pair in enumerate(pairs) for j in pair if j >= 0}
    result = {}
    for prefix, step, width in [("local", 2, 2*((p.k+3)//4)), ("shared", 1, len(pairs))]:
        totals = [[0]*5 for _ in range(2)]
        for row in rows:
            groups = defaultdict(set)
            for j in row:
                slot = j//4*2+j % 2 if step == 2 else ids[j]
                groups[slot//4096].add(slot % 4096)
            for segment, used in groups.items():
                cap = min(4096, width-4096*segment)
                for i, best in enumerate(solutions(tuple(sorted(used)), cap, step)):
                    a, b, span, _, exc = best
                    acc = totals[i]
                    acc[0] += exc
                    acc[1] += span
                    acc[2] += int(span > 0)
                    acc[3] += int(span > 0 and exc > 0)
                    acc[4] += b if i else a
        for i, (count, dense, pieces, mixed, loops) in enumerate(totals):
            size = (0 if step == 2 else 8*width)+4*(count+p.m*((width+4095)//4096)+mixed)+2*dense
            table = 128*((width+7)//8) if count+dense else 0
            name = prefix+"-patch"+("-bytes" if i else "")
            result[name] = dict(retained_B=size, records=count, dense_pairs=dense, dense_segments=pieces,
                                right_B=0 if p.n == 4 else 4*p.k, table_B=table,
                                temp_B=0 if p.n == 4 else 16*p.m, loop_insns=loops, mixed=mixed)
    return result


def generated(kind, width, exceptions):
    # Left positions in the first and last thirds are deliberately disjoint.
    m, k, n = 64, 1024, 4
    rng = random.Random(123793+width*3+exceptions)
    a = []
    for _ in range(m):
        start = rng.randrange(16, 310-width)
        active = set(range(start, start+width))
        if kind == "noise":
            active.update(rng.sample(range(433, 1024), exceptions))
        else:
            other = rng.randrange(650, 1024-exceptions)
            active.update(range(other, other+exceptions))
        a.extend((rng.randrange(-128, 128) or 1) if j in active else 0 for j in range(k))
    b = [rng.randrange(-128, 128) for _ in range(k*n)]
    return pc.Problem(f"{kind}-{width:03}-{exceptions:03}", m, k, n, a, b)


def problems(suite):
    if suite == "noise":
        for width in (32, 224):
            for exceptions in (1, 2, 3, 4, 9, 31):
                yield generated(suite, width, exceptions)
    elif suite == "islands":
        for width in (16, 48, 96, 192):
            p = generated(suite, 96, width)
            yield p
            yield pc.permute(p)
    else:
        yield from pc.problems(suite)


def series(suite):
    buf = bytearray(32)
    tests = []
    for p in problems(suite):
        data, meta, tables = pc.encode(p)
        buf += data
        for info in tables.values():
            info["mixed"] = 0
        tables.update(configurations(p))
        tests.append((dict(suite=suite, **meta), tables))
    if len(tests) != TOTALS[suite] or len(buf) > 96 << 20:
        raise ValueError("wrong exception suite")
    struct.pack_into("<4I", buf, 0, pc.MAGIC, len(buf), len(tests), 0)
    return buf, tests
