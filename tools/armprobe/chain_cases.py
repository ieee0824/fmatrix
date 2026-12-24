"""Independent tiled suffix solver and 25-format geometry for PMM1."""
from collections import Counter
from functools import lru_cache
import struct

if __package__:
    from . import chain_inputs as ci, two_cases as two
else:
    import chain_inputs as ci
    import two_cases as two


pc = ci.pc
CHAIN = tuple(x.replace("-two", "-chain") for x in two.TWO)
NAMES = two.NAMES+CHAIN
TOTALS = ci.TOTALS
PRIOR = two.TOTALS
DEVELOPMENT = two.DEVELOPMENT


@lru_cache(maxsize=8192)
def solve(cells, step, small=False, cap=0):
    """Tile the suffix with a single explicit cell or a dense block.

    Keep actual (not relaxed) mixed and terminal costs. Adjacent dense
    blocks fuse. Histories can share all future transitions if they agree
    on adjacency, whether any dense block was used, and exact zero vs
    nonzero remainder class. For a bounded check also retain the run count.
    """
    stride = 8//step
    assert step in (1, 2) and len(cells) % stride == 0
    total = sum(cells)
    if not total:
        return 16, 0, 0, 0, 0
    base = (0, 27) if small else (27, 0)
    ring = [{} for _ in range(stride+1)]
    ring[0][False, 0, 0] = (*base, 0, 0, 0)
    for i, count in enumerate(reversed(cells), 1):
        dest = ring[i % len(ring)]
        dest.clear()
        for (adj, used, rem), (a, b, h, d, e) in ring[(i-1) % len(ring)].items():
            mixed = bool(count and h and not e)
            delta = 11*count-6*((e+count)//4-e//4)+13*mixed
            size = 4*(count+mixed)
            if small:
                delta, size = size, delta
            key = False, used, 1+(e+count) % 4 if e+count else 0
            val = a+delta, b+size, h, d, e+count
            if key not in dest or val < dest[key]:
                dest[key] = val
        if i >= stride:
            for (adj, used, rem), (a, b, h, d, e) in ring[(i-stride) % len(ring)].items():
                runs = h+(not adj)
                if cap and runs > cap:
                    continue
                delta = 54 if adj else 61 if h else 53+13*bool(e)
                size = 16+4*int(not adj and bool(h or e))
                if small:
                    delta, size = size, delta
                key = True, runs if cap else 1, rem
                val = a+delta, b+size, runs, d+1, e
                if key not in dest or val < dest[key]:
                    dest[key] = val
    a, b, h, d, e = min(dest.values(), key=lambda v: (*v[:3], -1 if not v[4] else (total-v[4]) % 4))
    cost, size = (b, a) if small else (a, b)
    return cost, size, h, d, e


def pieces(p, shared):
    """Visit segments in row order, including empty segments."""
    sc = pc.sc
    q = sc.lc.Problem(p.case, p.m, p.k, p.a, p.b[::p.n])
    rows = sc.support(q)
    if shared:
        pairs = sc.pairing(rows, "refine")
        mapping = {j: i for i, pair in enumerate(pairs) for j in pair if j >= 0}
        width, step = len(pairs), 1
    else:
        mapping = [2*(j//4)+j % 2 for j in range(p.k)]
        width, step = 2*((p.k+3)//4), 2
    size = 8*((width+7)//8)//step
    for row in rows:
        cells = bytearray(size)
        for slot in {mapping[c] for c in row}:
            cells[slot//step] += 1
        for i in range(0, size, 4096//step):
            yield bytes(cells[i:i+4096//step]), step


def tables(p, base):
    base = two.tables(p, base)
    for fields in base.values():
        fields["extra"] = fields["second"]
    for shared in (False, True):
        name = "shared" if shared else "local"
        costs = [Counter(), Counter()]
        for cells, step in pieces(p, shared):
            for small, acc in enumerate(costs):
                cost, size, h, d, e = solve(cells, step, small)
                mixed, extra = int(h and e > 0), max(0, h-1)
                # Preserve the old T column to allow full cost contrasts.
                t = 54*d+38*(e//4)+11*(e % 4)+12*mixed+10*extra
                assert cost == (27+t-int(h > 0)+mixed-3*extra if d+e else 16)
                acc.update(retained_B=4+size, records=e, dense_pairs=8*d,
                           dense_segments=int(h > 0), loop_insns=t, mixed=mixed,
                           second=int(h >= 2), extra=extra)
        for small, acc in enumerate(costs):
            template = base[name+"-two"]
            if shared:
                acc["retained_B"] += 8*((len({i % p.k for i, x in enumerate(p.a) if x})+1)//2)
            geom = {k: acc[k] for k in ("retained_B", "records", "dense_pairs", "dense_segments",
                                        "loop_insns", "mixed", "second", "extra")}
            base[name+"-chain"+("-bytes" if small else "")] = template | geom
    return base


def problems(suite):
    if suite in TOTALS:
        return ci.problems(suite)
    if suite in PRIOR:
        return ci.tc.problems(suite)
    return two.patch_cases.problems(suite)


def series(suite):
    data = bytearray(32)
    tests = []
    for p in problems(suite):
        frame, meta, base = pc.encode(p)
        data += frame
        tests.append((dict(suite=suite, **meta), tables(p, base)))
    if len(tests) != (TOTALS | PRIOR | DEVELOPMENT)[suite] or len(data) > 96 << 20:
        raise ValueError("invalid chain inputs")
    struct.pack_into("<4I", data, 0, pc.MAGIC, len(data), len(tests), 0)
    return data, tests
