"""Balanced-ternary partial tables. Rebuild from the wire and price ARMv6 positions."""
from argparse import ArgumentParser
from array import array
from collections import Counter, defaultdict
from functools import cache
from itertools import product
from struct import Struct, iter_unpack, pack
from sys import byteorder

from trit_pilot import cases, make, require


# These codes are for one trusted little-endian wire image. Signed IDs inside
# the planner are one-based. Both byte indices and table offsets on wire use 0.
DIRECT, PAIR, MIXED, OBSERVED, CORRECTED, ORDER2, ORDER3 = range(7)
HEAD = Struct("<IHBB")
MAX_WIDTH = 8


def indices(mask):
    while mask:
        bit = mask & -mask
        yield bit.bit_length()-1
        mask -= bit


def mask_pair(values):
    return (sum(1 << j for j, x in enumerate(values) if x > 0),
            sum(1 << j for j, x in enumerate(values) if x < 0))


def neighbors(columns):
    """Nearest column up to a sign. The recipe itself names original columns."""
    patterns = [mask_pair(row) for row in columns]
    remaining = set(range(len(columns)))
    order = [0]
    remaining.remove(0)
    while remaining:
        p, n = patterns[order[-1]]

        def distance(j):
            u, v = patterns[j]
            equal = ((p & u) | (n & v)).bit_count()
            opposite = ((p & v) | (n & u)).bit_count()
            return (p | n | u | v).bit_count() - max(equal, opposite), j

        order.append(min(remaining, key=distance))
        remaining.remove(order[-1])
    return tuple(order)


@cache
def digits(q):
    """Nonzero trits of canonical q, with 1-based positions from the right."""
    out = []
    j = 0
    while q:
        j += 1
        trit = (q + 1) % 3 - 1
        q = (q - trit) // 3
        if trit:
            out.append(trit*j)
    return tuple(out)


def rep(q, block):
    return tuple((block[-abs(v)] + 1) * (1 if v > 0 else -1) for v in digits(q))


def fixed_blocks(k, mixed):
    """Take triples first if a full pair (plus an odd singleton) suffix fits."""
    space = 512 if mixed else 256
    start = 0
    while start < k:
        left = k - start
        size = min(2, left)
        if mixed and left >= 3:
            pairs, single = divmod(left - 3, 2)
            if 13 + 4*pairs + single <= space:
                size = 3
        space -= (3**size-1)//2
        require(space >= 0, "fixed capacity")
        yield tuple(range(start, start+size))
        start += size


def fixed_keys(block):
    # The register store order for a triple is the original pair, z,
    # then v-z and v+z for each of the four stored pair values v.
    if len(block) == 1:
        return (1,)
    if len(block) == 2:
        return (3, 2, 1, 4)
    return (9, 6, 3, 12, 1, 8, 10, 5, 7, 2, 4, 11, 13)


def packed_columns(columns):
    # Each digit is unsigned in 0..2. Even on big-endian hosts the same
    # native byte order is used on both sides of the packed radix update.
    require(array("H").itemsize == 2 and 3**MAX_WIDTH <= 65536, "packed trits")
    return tuple(int.from_bytes(array("H", (x+1 for x in col)), byteorder)
                 for col in columns)


def intervals(packed, order, start, m, limit):
    code = center = 0
    for j in range(start, min(start+limit, len(order))):
        code = code*3 + packed[order[j]]
        center = center*3 + 1
        values = memoryview(code.to_bytes(2*m, byteorder)).cast("H")
        yield values, center


def partition(packed, order, m):
    """Nondominated states for all suffixes. No more than 512 right slots."""
    k = len(order)
    dp = [None]*k + [{0: (0, 0, 0, 0)}]
    for i in reversed(range(k)):
        best = {}
        for j, (values, center) in enumerate(intervals(packed, order, i, m, MAX_WIDTH), i+1):
            hist = Counter(values)
            used = {abs(v-center) for v in hist if v != center}
            d = len(used)
            if d > 512:
                # Restriction sends every extension of a nonzero representative
                # back to its old sign class, so extending cannot reduce d.
                break
            t = m - hist[center]
            s = sum(len(digits(v)) for v in used)
            cost = 11*d + 4*(t+s)
            length = 2*d + s + 2*t
            for nd, (later, size, *_) in dp[j].items():
                if d+nd > 512:
                    break
                item = (cost+later, length+size, j, nd)
                if d+nd not in best or item < best[d+nd]:
                    best[d+nd] = item
        # The preceding intervals may always use a cheaper suffix of smaller d.
        frontier = {}
        prev = None
        for d, item in sorted(best.items()):
            if prev is None or item[:2] < prev:
                frontier[d] = item
                prev = item[:2]
        dp[i] = frontier
    result = {}
    for limit in (256, 512):
        d = max(t for t in dp[0] if t <= limit)
        score = dp[0][d][:2]
        blocks = []
        i = 0
        while i < k:
            _, _, j, d = dp[i][d]
            blocks.append(order[i:j])
            i = j
        result[limit] = score, tuple(blocks)
    return result


def exact(packed, m, blocks, complete):
    """Build a literal dictionary and signed selector lists."""
    recipe = []
    rows = [[] for _ in range(m)]
    for block in blocks:
        values, center = list(intervals(packed, block, 0, m, len(block)))[-1]
        keys = (fixed_keys(block) if complete else
                sorted({abs(v-center) for v in values if v != center}))
        lookup = {}
        for key in keys:
            recipe.append(rep(key, block))
            lookup[key] = len(recipe)
        for row, v in zip(rows, values, strict=True):
            q = v-center
            if q:
                row.append(lookup[abs(q)] if q > 0 else -lookup[-q])
    return recipe, rows


def residual(a, b, p, n):
    """Signs disagreeing at j must emit *two* copies of the correction."""
    return ([j+1 for mask in (a & ~p, n & ~b) for j in indices(mask)] +
            [-j-1 for mask in (b & ~n, p & ~a) for j in indices(mask)])


def candidates(bits, order, width):
    """Exact observed prototypes ranked by savings on their own sign class."""
    groups = []
    for start in range(0, len(order), width):
        mask = sum(1 << j for j in order[start:start+width])
        counts = Counter()
        for a, b in bits:
            p, n = a & mask, b & mask
            if p < n:
                p, n = n, p
            counts[p, n] += 1
        rank = []
        for (p, n), freq in counts.items():
            s = (p | n).bit_count()
            benefit = 4*(s-1)*freq - (11+4*s)
            if benefit > 0:
                rank.append((benefit, s, p, n))
        groups.append((mask, sorted(rank, reverse=True)))
    return groups


def corrected(bits, groups, k, limit):
    """One prototype per block and exact singleton corrections. No spilled rows."""
    rows = [[] for _ in bits]
    recipe = [(i+1,) for i in range(k)]
    quota = min(32, (limit-k)//len(groups))
    for mask, rank in groups:
        choices = [(0, 0, 0, 0)]*len(bits)
        for _, s, p, n in rank[:quota]:
            # Price only gains *over* existing choices. One near-duplicate
            # need not pay for the matches already covered by another.
            updates = []
            profit = 0
            label = len(recipe)+1
            for i, (a, b) in enumerate(bits):
                same = ((a & p) | (b & n)).bit_count()
                opposite = ((a & n) | (b & p)).bit_count()
                save = 2*max(same, opposite) - s - 1
                gain = save - choices[i][0]
                if gain > 0:
                    profit += 4*gain
                    use = (save, label, p, n) if same > opposite else (save, -label, n, p)
                    updates.append((i, use))
            if profit > 11+4*s:
                recipe.append(tuple(residual(p, n, 0, 0)))
                for i, use in updates:
                    choices[i] = use
        for row, (a, b), (_, label, p, n) in zip(rows, bits, choices, strict=True):
            if label:
                row.append(label)
            row.extend(residual(a & mask, b & mask, p, n))
    return recipe, rows


def put(out, ids, raw):
    pos = [v-1 for v in ids if v > 0]
    neg = [-v-1 for v in ids if v < 0]
    require(len(pos)+len(neg) == len(ids) <= 128, "signed IDs")
    if raw:
        out.extend((128-len(neg), 128-len(pos)))
        out.extend(neg)
        out.extend(pos)
    else:
        out.extend((128-len(pos), 128-len(neg)))
        out.extend(pack(f"<{len(ids)}H", *(8*v for v in pos+neg)))


def wire(k, mode, recipe, rows, order=()):
    out = bytearray(HEAD.pack(len(rows), len(recipe), mode, k))
    if mode in (ORDER2, ORDER3):
        out.extend(order)
        if k & 1:
            out.append(0)
    elif mode in (OBSERVED, CORRECTED):
        for entry in recipe[k if mode == CORRECTED else 0:]:
            put(out, entry, True)
        if len(out) & 1:
            out.append(0)
    for row in rows:
        put(out, row, mode == DIRECT)
    return bytes(out)


def promote(symbol, values):
    require(all(-32768 <= x < 32768 for x in values), "16-bit lane")
    return (symbol, *values)


def apply_ids(table, pos, neg):
    # Independent coefficient check. A difference of at most 129 per digit
    # cannot cancel into a higher-order digit of balanced base 512.
    code = x = y = z = w = 0
    for idx in pos:
        a, b, c, d, e = table[idx]
        code += a
        x += b
        y += c
        z += d
        w += e
    for idx in neg:
        a, b, c, d, e = table[idx]
        code -= a
        x -= b
        y -= c
        z -= d
        w -= e
    return promote(code, (x, y, z, w))


def read_raw(data, off, raw):
    n, p = 128-data[off], 128-data[off+1]
    off += 2
    require(min(n, p) >= 0 and n+p <= len(raw), "raw count")
    value = apply_ids(raw, data[off+n:off+n+p], data[off:off+n])
    return value, off+n+p, n+p


def decode(data, b, cap):
    """Only the saved bytes and a new B are available in this function."""
    m, d, mode, k = HEAD.unpack_from(data)
    require(0 < m and 0 < len(b) == k <= 128 and d <= cap, "dimensions")
    require(all(len(r) == 4 and all(-128 <= x <= 127 for x in r) for r in b), "B")
    raw = [promote(1 << (9*j), row) for j, row in enumerate(b)]
    table = []
    off = HEAD.size
    terms = build = 0
    if mode == DIRECT:
        fixed = 10
    elif mode in (PAIR, MIXED, ORDER2, ORDER3):
        ordered = mode in (ORDER2, ORDER3)
        if ordered:
            order = data[off:off+k]
            require(sorted(order) == list(range(k)), "permutation")
            off += k + (k & 1)
            raw = [raw[j] for j in order]
        runs = Counter()
        for block in fixed_blocks(k, mode in (MIXED, ORDER3)):
            runs[len(block)] += 1
            x = raw[block[0]]
            if len(block) == 1:
                table.append(x)
                continue
            y = raw[block[1]]
            pair = [x, apply_ids((x, y), [0], [1]), y, apply_ids((x, y), [0, 1], [])]
            table.extend(pair)
            if len(block) == 3:
                z = raw[block[2]]
                table.append(z)
                for v in pair:
                    table.append(apply_ids((v, z), [0], [1]))
                    table.append(apply_ids((v, z), [0, 1], []))
        build = len(runs) + 6*runs[1] + 13*runs[2] + 41*runs[3]
        fixed = 12
        if ordered:
            build += k
            fixed += 1 + (k & 1)
    else:
        require(mode in (OBSERVED, CORRECTED), "wire mode")
        if mode == CORRECTED:
            table.extend(raw)
            build += 5+4*k
        fixed = 18 if d > len(table) else 15
        for _ in range(len(table), d):
            value, off, s = read_raw(data, off, raw)
            table.append(value)
            build += 11 + 4*s
        if off & 1:
            require(data[off] == 0, "dictionary padding")
            off += 1
    require(len(table) == d, "table extent")
    prefix = off
    output = []
    for _ in range(m):
        if mode == DIRECT:
            value, off, t = read_raw(data, off, raw)
        else:
            p, n = 128-data[off], 128-data[off+1]
            off += 2
            t = p+n
            require(min(p, n) >= 0 and t <= k and not off & 1, "counts / alignment")
            ids = [v//8 for v, in iter_unpack("<H", data[off:off+2*t]) if v % 8 == 0]
            require(len(ids) == t, "selector extent / alignment")
            off += 2*t
            value = apply_ids(table, ids[:p], ids[p:])
        output.append(value)
        terms += t
    require(off == len(data) == prefix+2*m+(1 if mode == DIRECT else 2)*terms, "wire end")
    scan = (15 if mode == DIRECT else 13)*m + 4*terms
    return output, dict(terms=terms, slots=d, left_B=off, payload_B=off-HEAD.size,
                        recipe_B=prefix-HEAD.size, work_B=8*d, build=build, scan=scan,
                        fixed=fixed, total=fixed+build+scan)


def check(c, data, cap, ref, method):
    values, metrics = decode(data, c.b, cap)
    require(values == ref, (c.name, method, cap, "symbolic or numeric result"))
    return dict(case=c.name, band=c.band, m=c.m, cap=cap, method=method, **metrics)


def evaluate(c):
    """Yield only independently decoded plans. No right data enter plan selection."""
    k, m = c.k, c.m
    columns = tuple(zip(*c.rows, strict=True))
    packed = packed_columns(columns)
    order = neighbors(columns)
    source = tuple(range(k))
    partitions = [partition(packed, o, m) for o in dict.fromkeys((source, order))]
    bits = [mask_pair(row) for row in c.rows]
    direct = [residual(a, b, 0, 0) for a, b in bits]
    ref = [promote(sum(x << (9*j) for j, x in enumerate(row)), expected)
           for row, expected in zip(c.rows, c.expected, strict=True)]
    baseline = check(c, wire(k, DIRECT, [], direct), 256, ref, "direct")
    widths = tuple(dict.fromkeys((min(16, k), k)))
    groups = [(w, candidates(bits, order, w)) for w in widths]
    for cap in (256, 512):
        yield dict(baseline, cap=cap)
        complete = tuple(fixed_blocks(k, cap == 512))
        recipe, rows = exact(packed, m, complete, True)
        mode = MIXED if cap == 512 else PAIR
        yield check(c, wire(k, mode, recipe, rows), cap, ref, "complete")
        blocks = tuple(tuple(order[j] for j in block) for block in complete)
        recipe, rows = exact(packed, m, blocks, True)
        mode = ORDER3 if cap == 512 else ORDER2
        yield check(c, wire(k, mode, recipe, rows, order), cap, ref, "ordered")
        score, blocks = min(p[cap] for p in partitions)
        recipe, rows = exact(packed, m, blocks, False)
        observed = check(c, wire(k, OBSERVED, recipe, rows), cap, ref, "observed")
        require(observed["build"]+4*observed["terms"] == score[0], "DP positions")
        require(observed["payload_B"]-2*m == score[1]+(score[1] & 1), "DP size")
        yield observed
        for width, group in groups:
            recipe, rows = corrected(bits, group, k, cap)
            yield check(c, wire(k, CORRECTED, recipe, rows), cap, ref, f"correct{width}")


def brute(rows, cap):
    """Independent, short-panel cut enumeration on tuples (no radix codes)."""
    k = len(rows[0])
    best = None
    for cut in range(1 << (k-1)):
        lo = d = s = t = 0
        for j in range(1, k+1):
            if j < k and not cut & (1 << (j-1)):
                continue
            keys = set()
            for row in rows:
                v = row[lo:j]
                if any(v):
                    keys.add(max(v, tuple(-x for x in v)))
                    t += 1
            d += len(keys)
            s += sum(sum(x != 0 for x in v) for v in keys)
            lo = j
        score = 11*d+4*(s+t), 2*d+s+2*t
        if d <= cap and (best is None or score < best):
            best = score
    return best


def selftest():
    for k in range(1, 7):
        c = make("corners", "tiny", product((-1, 0, 1), repeat=k), k+3)
        plans = partition(packed_columns(tuple(zip(*c.rows))), tuple(range(k)), c.m)
        for cap in (256, 512):
            require(plans[cap][0] == brute(c.rows, cap), "partitions")
        list(evaluate(c))
    for k in (1, 7, 8, 9, 127, 128):
        for rows in ([(0,)*k], [(-1,)*k, (1,)*k, (0,)*k]):
            list(evaluate(make("boundary", "tiny", rows, 3)))
    # Force the largest valid halfword and both +/-2 corrections. The B
    # rows in the independent decoder all contain the negative endpoint.
    bits = [(255, 0)]*64+[(254, 1), (1, 254)]
    mask, templates = candidates(bits, tuple(range(8)), 8)[0]
    recipe, rows = corrected(bits, [(mask, templates[:1])], 8, 256)
    require(rows[-2].count(-1) == rows[-1].count(1) == 2, "double correction")
    values, _ = decode(wire(8, CORRECTED, recipe, rows), [(-128,)*4]*8, 256)
    require(values[-2][1:] == (-768,)*4 and values[-1][1:] == (768,)*4, "signed edge")
    for cap in (256, 512):
        values, _ = decode(wire(1, OBSERVED, [(1,)]*cap, [[cap], [-cap], []]),
                           [(-128,)*4], cap)
        require([w[1] for w in values] == [-128, 128, 0], "last offset")
    # Keep the same bytes, change *every* value of B. The two rows use
    # opposite signs of an entry with a negative first term in the wire.
    data = wire(3, OBSERVED, [(1, -2, 3)], [[1], [-1], []])
    for b in (((-128, 127, -3, 1), (127, -128, -7, 2), (-128, 127, 5, 3)),
              ((127, -128, 0, 4), (0, 127, -128, 6), (127, -128, -2, 7))):
        expect = tuple(x-y+z for x, y, z in zip(*b))
        got, _ = decode(data, b, 256)
        require([v[1:] for v in got] == [expect, tuple(-v for v in expect), (0,)*4],
                "same recipe with different B")
    # The sign choice is optimal within the one-prototype family, including
    # zero-to-nonzero corrections. Verify the saving formula independently.
    ternary = tuple(product((-1, 0, 1), repeat=4))
    for row in ternary:
        for basis in ternary:
            s = sum(v != 0 for v in basis)
            same = sum(x == v != 0 for x, v in zip(row, basis))
            opposite = sum(x == -v != 0 for x, v in zip(row, basis))
            direct = sum(map(abs, row))
            cost = 1 + min(sum(abs(x-sign*v) for x, v in zip(row, basis))
                           for sign in (-1, 1))
            require(direct-cost == 2*max(same, opposite)-s-1, "prototype gain")


def choose(records, cap):
    """Smaller tables remain legal with a larger workspace budget."""
    groups = defaultdict(list)
    for r in records:
        if r["cap"] <= cap:
            groups[r["case"]].append(r)
    return [min(group, key=lambda r: (r["total"], r["left_B"], r["method"]))
            for group in groups.values()]


def totals(detail):
    records = []
    for c in cases():
        records.extend(evaluate(c))
    require(len({r["case"] for r in records}) == 26, "pilot size")
    for cap in (256, 512):
        subset = [r for r in records if r["cap"] == cap]
        print("capacity", cap, "slots")
        winner = choose(records, cap)
        print("wins", dict(Counter(r["method"] for r in winner)))
        keys = ("terms", "build", "scan", "fixed", "total", "left_B", "recipe_B")
        print("method", *keys, "peak_B")
        for method in dict.fromkeys([r["method"] for r in subset]+["pick"]):
            group = winner if method == "pick" else [r for r in subset if r["method"] == method]
            print(method, *(sum(r[k] for r in group) for k in keys), max(r["work_B"] for r in group))
        print("band direct complete ordered observed correct16 correct128 pick")
        for band in dict.fromkeys(r["band"] for r in subset):
            print(band, *(sum(r["total"] for r in subset if r["method"] == method and r["band"] == band)
                          for method in dict.fromkeys(r["method"] for r in subset)),
                  sum(r["total"] for r in winner if r["band"] == band))
        if detail:
            print("case method d", *keys)
            for r in winner:
                print(r["case"], r["method"], r["slots"], *(r[k] for k in keys))


if __name__ == "__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--selftest", action="store_true", help="run only small independent checks")
    cli.add_argument("--detail", action="store_true", help="list each selected plan")
    args = cli.parse_args()
    selftest()
    print("corner cases OK")
    if not args.selftest:
        totals(args.detail)
