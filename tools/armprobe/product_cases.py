"""Fixed row-major products, independent sparse/packed sizes and answer bytes."""
from array import array
from collections import defaultdict
from dataclasses import dataclass
import hashlib
import random
import struct

if __package__:
    from . import shared_cases as sc
else:
    import shared_cases as sc

MAGIC = 0x314d4d50
NAMES = ("dense", "csr", "indexed", "direct", "near1", "near2", "shared",
         "local-ops", "local-bytes", "shared-ops", "shared-bytes", "wide-near", "wide-shared")
TOTALS = {"edge": 17, "wide": 8, "mix": 9, "windows": 12, "scattered": 8,
          "permutations": 10, "public": 6, "columns": 12, "shapes": 5}


@dataclass
class Problem:
    case: str
    m: int
    k: int
    n: int
    a: list
    b: list


def generated(name, m, k, n, kind, size=0, extra=0, seed=657193):
    rng = random.Random(seed+13*k+91*m+size)
    a = []
    for i in range(m):
        row = [0]*k
        if kind == "edge":
            active = (range(k), [], [k-1], range(0, k, 3), range(k//2, k), [0])[i % 6]
        elif kind == "mix":
            active = range(k) if i % 8 < size else rng.sample(range(k), max(1, k//64))
        elif kind == "window":
            start = rng.randrange(k-size+1)
            active = set(range(start, start+size))
            active.update(rng.sample(range(k), extra))
        elif kind == "scattered":
            active = rng.sample(range(k), size)
        elif kind == "zero":
            active = []
        else:
            raise ValueError(kind)
        for j in sorted(active):
            row[j] = -128 if kind == "edge" and i == 0 else rng.randrange(-128, 128) or 1
        a.extend(row)
    b = [rng.randrange(-128, 128) for _ in range(k*n)]
    if kind == "edge":
        b[::n] = [-128]*k
    return Problem(name, m, k, n, a, b)


def permute(p):
    idx = list(range(p.k))
    random.Random(p.k+357125).shuffle(idx)
    return Problem(p.case+"-shuffle", p.m, p.k, p.n,
                   [p.a[i+j] for i in range(0, len(p.a), p.k) for j in idx],
                   [p.b[j*p.n+t] for j in idx for t in range(p.n)])


def problems(suite):
    if suite == "edge":
        for k in (1, 2, 3, 4, 5, 7, 8, 9, 13, 15, 16, 17, 31, 32, 33):
            yield generated(f"edge-{k:02}", 12, k, 1+k % 9, "edge")
        for n in (4, 7):
            yield generated(f"zero-{n}", 11, 125, n, "zero")
    elif suite == "wide":
        for k in (8191, 8192, 8193, 8215, 16385, 32769, 65537, 131071):
            yield generated(f"wide-{k:06}", 6, k, 5, "edge")
    elif suite == "mix":
        for i in range(9):
            yield generated(f"mix-{i}", 128, 1024, 4, "mix", i)
    elif suite == "windows":
        for d in (16, 63, 128, 257):
            for extra in (0, 1, 4):
                yield generated(f"window-{d:03}-{extra}", 128, 1024, 4, "window", d, extra)
    elif suite == "scattered":
        for d in (3, 17, 67, 139, 256, 361, 512, 900):
            yield generated(f"scattered-{d:03}", 127, 1021, 4, "scattered", d)
    elif suite == "permutations":
        for size in (64, 128, 512):
            p = generated(f"perm-window-{size}", 96, 768, 4, "window", size)
            yield p
            yield permute(p)
        for size in (1, 5):
            p = generated(f"perm-mix-{size}", 96, 768, 4, "mix", size)
            yield p
            yield permute(p)
    elif suite == "public":
        for kind, w, k, start in (("mnist", 4, 784, 6144), ("mnist", 1, 784, 6144),
                                  ("chess", 2, 36, 2304)):
            rows = sc.lc.public_rows(kind)[start:start+544]
            a, b = sc.lc.public_pair(rows, kind, w, 512, k, 4)
            p = Problem(f"{kind}-{w}-slice", 512, k, 4, a, b)
            yield p
            yield permute(p)
    elif suite == "columns":
        for n in (1, 2, 3, 4, 5, 7, 8, 9, 16, 31, 64, 257):
            yield generated(f"columns-{n:03}", 64, 256, n, "window", 63)
    elif suite == "shapes":
        for m, k, n, kind, size in ((32, 8, 64, "mix", 8), (256, 96, 320, "window", 16),
                                     (96, 320, 96, "mix", 3), (128, 128, 128, "scattered", 89),
                                     (192, 255, 257, "scattered", 15)):
            yield generated(f"shape-{m}x{k}x{n}", m, k, n, kind, size)
    else:
        raise ValueError(suite)


def mix_counts(rows, slots, natural, space):
    """Set oracle. Cost matches ARM inner repetitions only."""
    count = dense = portions = loops = 0
    for row in rows:
        touched = defaultdict(set)
        for c in row:
            touched[c//4096].add(c % 4096)
        for used in touched.values():
            length = max(used)-min(used)+1
            if natural:
                length = 2*(max(used)//2-min(used)//2+1)
            groups = (length+7)//8
            r = len(used)
            costs = [(4*r, 38*(r//4)+11*(r % 4), False),
                     (16*groups, 54*groups, True)]
            _, cost, packed = min(costs, key=lambda t: t if space else (t[1], t[0], t[2]))
            loops += cost
            if packed:
                portions += 1
                dense += groups*8
            else:
                count += r
    base = 0 if natural else slots*8
    size = base+4*(count+len(rows)*((slots+4095)//4096))+2*dense
    table = 128*((slots+7)//8) if count+dense else 0
    return size, count, dense, portions, table, loops


def configurations(p):
    m, k, n = p.m, p.k, p.n
    q = sc.lc.Problem(p.case, m, k, p.a, p.b[::n])
    rows = sc.support(q)
    z = sum(map(len, rows))
    pairs = sc.pairing(rows, "refine")
    ids = {j: i for i, pair in enumerate(pairs) for j in pair if j >= 0}
    shared = [{ids[j] for j in row} for row in rows]
    local = [{j//4*2+j % 2 for j in row} for row in rows]
    tables = {}
    def add(name, size, records, dense, portions, table, loops=0):
        tables[name] = dict(retained_B=size, records=records, dense_pairs=dense,
                            dense_segments=portions, right_B=0 if n == 4 else 4*k,
                            table_B=table, temp_B=0 if n == 4 else 16*m, loop_insns=loops)
    stride = 16*((k+15)//16)
    add("dense", m*stride, 0, m*stride//2, m, 8*stride)
    for name, span, table in (("csr", 65536, 0), ("indexed", 8192, 8*k)):
        add(name, 4*(z+m*((k+span-1)//span)), z, 0, 0, table if z else 0)
    for name, radius, limit in (("near1", 1, 4096), ("near2", 2, 4096), ("wide-near", 1, 16384)):
        d = sc.bc.matching(q, radius, limit)
        size = 4*(d.records+d.pieces)
        add(name, size, d.records, 0, 0, 16*k*radius if z else 0)
        if name == "wide-near":
            add("direct", size, d.records, 0, 0, 0)
    for name, span in (("shared", 4096), ("wide-shared", 16384)):
        r = sum(map(len, shared))
        size = 8*len(pairs)+4*(r+m*((len(pairs)+span-1)//span))
        add(name, size, r, 0, 0, 16*len(pairs))
    for name, used, slots in (("local", local, (k+1)//2), ("shared", shared, len(pairs))):
        for how in ("ops", "bytes"):
            add(f"{name}-{how}", *mix_counts(used, slots, name == "local", how == "bytes"))
    return z, len(ids), tables


def signed_bytes(values, count):
    # A dense view of a large sparse input can have millions of entries.
    # A signed-byte array is already in wire order; do not expand it into
    # a temporary tuple of Python integers for struct.pack.
    if isinstance(values, array) and values.typecode == "b":
        if len(values) != count:
            raise ValueError("wrong operand length")
        return values.tobytes()
    return struct.pack(f"<{count}b", *values)


def frame(p):
    """Encode exactly the same operands and reference for any PMM1 study."""
    a = signed_bytes(p.a, p.m*p.k)
    b = signed_bytes(p.b, p.k*p.n)
    cols = [p.b[j::p.n] for j in range(p.n)]
    answer = []
    for i in range(0, len(p.a), p.k):
        nonzero = [(j, v) for j, v in enumerate(p.a[i:i+p.k]) if v]
        answer.extend(sum(v*col[j] for j, v in nonzero) for col in cols)
    y = struct.pack(f"<{len(answer)}i", *answer)
    buf = bytearray(32)
    for data in (a, b, y):
        buf += data
        buf += bytes(-len(buf) % 32)
    struct.pack_into("<4I", buf, 0, len(buf), p.m, p.k, p.n)
    return buf, hashlib.sha256(a+b).hexdigest(), hashlib.sha256(y).hexdigest()


def encode(p):
    buf,inputs,answer = frame(p)
    z, active, tables = configurations(p)
    info = dict(case=p.case, m=p.m, k=p.k, n=p.n, nnz=z, active=active,
                inputs=inputs, answer=answer)
    return buf, info, tables


def series(suite):
    buf = bytearray(32)
    tests = []
    for p in problems(suite):
        data, info, tables = encode(p)
        buf += data
        tests.append((dict(suite=suite, **info), tables))
    if len(tests) != TOTALS[suite] or len(buf) > 96 << 20:
        raise ValueError("wrong row product suite")
    struct.pack_into("<4I", buf, 0, MAGIC, len(buf), len(tests), 0)
    return buf, tests
