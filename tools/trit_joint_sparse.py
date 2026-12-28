"""Ternary dictionaries, signed backward references and a median correction.

Development panels only. Prices model A32 instructions, never elapsed time.
"""
from argparse import ArgumentParser
from collections import Counter, defaultdict
from itertools import product
from struct import pack, unpack_from

from trit_basis import State, grow, original, reuse_slots
from trit_pilot import cases, make, require


def indices(bits):
    while bits:
        bit = bits & -bits
        yield bit.bit_length()-1
        bits ^= bit


def dictionary(state):
    """Physical (x, y, z, subtract) commands and signed row masks."""
    require(state.height == state.m and state.k == 128, "input shape")
    ops = []
    for j, cmd in enumerate(state.program):
        u, v = cmd[:2]
        z = cmd[2] if len(cmd) == 3 else 128+j
        ops.append((min(u, v), max(u, v), z, u > v))
    positive, negative = [0]*state.m, [0]*state.m
    mask = (1 << state.m)-1
    for k, v in enumerate(state.columns):
        bit = 1 << k
        for i in indices(v & mask):
            positive[i] |= bit
        for i in indices(v >> state.m):
            negative[i] |= bit
    return tuple(ops), tuple((0, p, n, 0) for p, n in zip(positive, negative))


def width(row):
    _, p, n, two = row
    return p.bit_count()+n.bit_count()+two.bit_count()


def parents(rows, slots, window=256, opposite=True):
    """One XOR and popcount per orientation, ties favor the newest parent."""
    require(1 <= window <= 256, "parent window")
    history = [None]*window
    for i, row in enumerate(rows):
        _, p, n, _ = row
        key = p | n << slots
        best, back = key.bit_count()-2, 0
        if best > 0:
            for j in range(i-1, max(-1, i-1-window), -1):
                a, b = history[j % window]
                cost = (key ^ a).bit_count()
                if cost < best:
                    best, back = cost, i-j
                if opposite and best:
                    cost = (key ^ b).bit_count()
                    if cost < best:
                        best, back = cost, j-i
                if not best:
                    break
        history[i % window] = key, n | p << slots
        if not back:
            yield row
            continue
        _, x, y, _ = rows[i-abs(back)]
        if back < 0:
            x, y = y, x
        d = (back, (p & ~x) | (y & ~n), (n & ~y) | (x & ~p), (p & y) | (n & x))
        require(width(d) == best and (p & x or n & y), "uncancelled reference")
        yield d


def live(ops):
    """Keep only equations whose three operand versions survive all writes."""
    written = 0
    for x, y, z, sub in reversed(ops):
        if z not in (x, y) and not (written & ((1 << x) | (1 << y) | (1 << z))):
            yield x, y, z, sub
        written |= 1 << z


def flip(col):
    p, n, two = col
    return n, p, two


def shift(col, down, up):
    """Subtract +1 on down and -1 on up, using three row bit masks."""
    p, n, two = col
    bigger = (n & down) | (p & up)
    require(not (bigger & two), "coefficient exceeds two")
    return (p & (~down | two) | (up & ~(p | n)),
            n & (~up | two) | (down & ~(p | n)),
            two & ~(down | up) | bigger)


def median(a, b, c):
    """Subtract the coordinatewise median. At most two unit moves per row."""
    for _ in range(2):
        p = a[0] & b[0] | c[0] & (a[0] | b[0])
        n = a[1] & b[1] | c[1] & (a[1] | b[1])
        if not (p | n):
            break
        a, b, c = shift(a, p, n), shift(b, p, n), shift(c, p, n)
    return a, b, c


def normalize(rows, ops, slots):
    """One reverse pass over surviving equations. Direct rows stay fixed."""
    cols = [[0, 0, 0] for _ in range(slots)]
    out = []
    for i, r in enumerate(rows):
        if r[0]:
            out.append([r[0], 0, 0, 0])
            bit = 1 << i
            for k in range(3):
                for j in indices(r[k+1]):
                    cols[j][k] |= bit
        else:
            out.append(r)
    for x, y, z, sub in live(ops):
        a, b, c = median(cols[x], flip(cols[y]) if sub else cols[y], flip(cols[z]))
        cols[x], cols[y], cols[z] = a, flip(b) if sub else b, flip(c)
    for j, col in enumerate(cols):
        for k, values in enumerate(col, 1):
            for i in indices(values):
                out[i][k] |= 1 << j
    require(all(width(a) <= width(b) for a, b in zip(out, rows)), "median enlarged a row")
    return tuple(map(tuple, out))


def signature(plan):
    for back, p, n, two in plan:
        require(not (p & n or two & ~(p | n)), "overlapping signed masks")
        yield (p.bit_count()+(p & two).bit_count(), n.bit_count()+(n & two).bit_count(),
               (back > 0)-(back < 0), 1)


def wire(ops, plan, dual=False):
    lo, hi = bytearray(), bytearray()
    for x, y, z, sub in ops:
        if dual:
            x, y, z, sub = 2*x, 2*y+sub, 2*z, False
        require(max(x, y, z) < 512, "physical index")
        lo.extend(pack("<I", x | y << 9 | sub << 19 | z << 23))
    for row, (pos, neg, mode, _) in zip(plan, signature(plan)):
        back, p, n, two = row
        require(pos+neg <= 128, "row overrun")
        if mode:
            hi.extend((129 if mode == 1 else 130, abs(back)-1))
        if dual:
            hi.append(128-pos-neg)
        else:
            hi.extend((128-pos, 128-neg))
        for sign, active in enumerate((p, n)):
            for j in indices(active):
                item = pack("<H", 8*(2*j+sign if dual else j))
                lo.extend(item)
                if (two >> j) & 1:
                    lo.extend(item)
    return bytes(lo+hi[::-1])


def coefficient(row):
    # Radix 512 exceeds twice the largest possible absolute coefficient
    # (128 signed terms plus an initial ternary row).
    return sum(x << (9*j) for j, x in enumerate(row) if x)


def replay(c, data, count, slots, dual=False):
    """Recover every coefficient and all four int32 outputs from the payload."""
    from struct import iter_unpack
    table = [None]*(slots*(1+dual))
    supports = [0]*len(table)

    def write(z, v, mask):
        table[z] = v
        supports[z] = mask
        if dual:
            require(not (z & 1), "dual destination")
            table[z+1] = tuple(-x for x in v)
            supports[z+1] = mask

    for j, row in enumerate(c.b):
        write(j*(1+dual), (1 << (9*j), *row), 1 << j)
    data = memoryview(data)
    lo, hi = 0, len(data)
    for _ in range(count):
        word, = unpack_from("<I", data, lo)
        lo += 4
        x, y, z = word & 511, (word >> 9) & 511, word >> 23
        factor = -1 if word & (1 << 19) else 1
        require(not (word & 0x740000) and (not dual or factor == 1), "command bits")
        u, v = table[x], table[y]
        require(u is not None and v is not None, "uninitialized source")
        merged = tuple(a+factor*b for a, b in zip(u, v))
        require(all(abs(n) <= 16384 for n in merged[1:]), "table lane")
        require(not supports[x] & supports[y], "dictionary supports must be disjoint")
        write(z, merged, supports[x] | supports[y])
    opposite = [tuple(-x for x in v) if v is not None else None for v in table]
    out = []
    for i, row in enumerate(c.rows):
        hi -= 1
        tag = data[hi]
        if tag in (129, 130):
            hi -= 1
            p = i-1-data[hi]
            require(0 <= p < i, "distance")
            a, b0, b1, b2, b3 = out[p]
            if tag == 130:
                a, b0, b1, b2, b3 = -a, -b0, -b1, -b2, -b3
            hi -= 1
            tag = data[hi]
        else:
            a = b0 = b1 = b2 = b3 = 0
        pos = 128-tag
        neg = 0
        if not dual:
            hi -= 1
            neg = 128-data[hi]
        require(min(pos, neg) >= 0 and pos+neg <= 128 and lo+2*(pos+neg) <= hi, "payload")
        for n, tab in ((pos, table), (neg, opposite)):
            for off, in iter_unpack("<H", data[lo:lo+2*n]):
                require(off % 8 == 0 and off < 8*len(tab), "selector")
                w, y0, y1, y2, y3 = tab[off >> 3]
                a += w
                b0 += y0
                b1 += y1
                b2 += y2
                b3 += y3
                require(-32128 <= b0 <= 32128 and -32128 <= b1 <= 32128 and
                        -32128 <= b2 <= 32128 and -32128 <= b3 <= 32128, "intermediate")
            lo += 2*n
        require(a == coefficient(row), "coefficients")
        require((b0, b1, b2, b3) == c.expected[i], "four output lanes")
        out.append((a, b0, b1, b2, b3))
    require(lo == hi, "extra input bytes")


def residual_state(plan):
    """Separate the first and second units into two independent row layers."""
    m = len(plan)
    cols = [0]*128
    for i, (_, p, n, two) in enumerate(plan):
        for sign, values in enumerate((p, n)):
            bit = 1 << (i+2*m*sign)
            for j in indices(values):
                cols[j] |= bit
            for j in indices(values & two):
                cols[j] |= bit << m
    return State(2*m, 128, 2*m, tuple(cols), (), (), (0,)*(2*m))


def collapse(plan, halves):
    m = len(plan)
    require(len(halves) == 2*m, "layer count")
    for (back, *_), (_, p, n, _), (_, q, r, _) in zip(plan, halves[:m], halves[m:]):
        require(not (p & r or q & n), "opposite units for one variable")
        yield back, p | q, n | r, p & q | n & r


def compare(c, verify=True, window=256):
    """Return prices by method. Only the optional replay reads B or Y."""
    from trit_joint_pipe import price
    result = {}

    def add(key, ops, plan, slots, ref=False, dual=False):
        rows = list(signature(plan))
        stats = dict(price(rows, len(ops), source="ref" if ref else "plain",
                           dual=dual, slots=slots))
        stats.update(refs=sum(bool(r[0]) for r in plan),
                     opposite=sum(r[0] < 0 for r in plan),
                     live=sum(1 for _ in live(ops)))
        if verify:
            payload = wire(ops, plan, dual)
            require(len(payload) == stats["left"], "left byte count")
            replay(c, payload, len(ops), slots, dual)
        result[key] = stats

    initial = original(c)
    _, raw = dictionary(initial)
    add("single", (), raw, 128)
    rawref = tuple(parents(raw, 128, window))
    add("back", (), rawref, 128, True)
    add("signed", (), raw, 128, False, True)
    add("signedback", (), rawref, 128, True, True)
    residual = residual_state(rawref)
    trained, = grow(residual, (1024,), live_limit=512)
    long, = grow(initial, (1024,), live_limit=512)
    for cap, suffix in ((256, "2"), (512, "4")):
        delta = reuse_slots(residual, trained, cap)
        cmd, halves = dictionary(delta)
        folded = tuple(collapse(rawref, halves))
        add("delta"+suffix, cmd, folded, len(delta.columns), True)
        if cap == 256:
            add("dualdelta4", cmd, folded, len(delta.columns), True, True)
        state = reuse_slots(initial, long, cap)
        ops, base = dictionary(state)
        slots = len(state.columns)
        chosen = tuple(parents(base, slots, window))
        adjusted = normalize(chosen, ops, slots)
        add("dict"+suffix, ops, base, slots)
        add("xor"+suffix, ops, chosen, slots, True)
        add("med"+suffix, ops, adjusted, slots, True)
        if cap == 256:
            add("dual4", ops, base, slots, False, True)
            add("dualmed4", ops, adjusted, slots, True, True)
    return result


def checks():
    # Check all possible 3-way medians that fit the two-event invariant.
    def col(x):
        return int(x > 0), int(x < 0), int(abs(x) == 2)
    count = 0
    for xyz in product(range(-2, 3), repeat=3):
        k = sorted(xyz)[1]
        diffs = tuple(a-k for a in xyz)
        if max(map(abs, diffs)) > 2:
            continue
        got = median(*(col(x) for x in xyz))
        require(got == tuple(col(x) for x in diffs), "scalar median")
        best = min(sum(abs(x-t) for x in xyz) for t in range(-5, 6))
        require(sum(map(abs, diffs)) == best, "local optimum")
        count += 1

    for sub, reverse in product((False, True), repeat=2):
        # Six terms in the child, two after XOR, one after the median.
        shared = 31 << 2
        a, b = 1 | shared, (1 << 128) | shared
        plain = ((0, 0, a, 0) if reverse else (0, a, 0, 0),) + ((0, 0, 0, 0),)*255
        plain += ((0, b, 0, 0),)
        ops = ((0, 1, 128, sub),)
        x = -1 if reverse else 1
        left = [(x, 0)+(x,)*5+(0,)*121] + [(0,)*128]*255
        left.append((1, -1 if sub else 1)+(1,)*5+(0,)*121)
        c = make("distance", "check", left, 2026)
        chosen = tuple(parents(plain, 129))
        final = normalize(chosen, ops, 129)
        require(width(chosen[-1]) == 2 and width(final[-1]) == 1 and
                final[-1][0] == 256*x, "endpoint or sign")
        require(not tuple(parents(plain, 129, 255))[-1][0], "window cutoff")
        for rows in (plain, chosen, final):
            for dual in (False, True):
                replay(c, wire(ops, rows, dual), len(ops), 129, dual)

    # Four shared singletons, then a 124-element chain starting at
    # the last column. Removing that last column breaks the whole chain.
    ops = ((4, 127, 128, False),) + tuple((j, 123+j, 124+j, False) for j in range(5, 127))
    literal = ((0, (1 << 250) | 15, 0, 0), (0, (1 << 127)-1, 0, 0))
    raw = tuple(parents(literal, 251))
    short = normalize(raw, ops, 251)
    require(raw[-1] == (1, (1 << 127)-16, 1 << 250, 0) and
            short[-1] == (1, 0, 1 << 127, 0), "sharp chain")
    c = make("sharp", "check", [(1,)*128, (1,)*127+(0,)], 11)
    require(c.expected[0][2]+sum(v[2] for v in c.b[4:127]) == -32128, "sharp bound")
    for rows in (literal, raw, short):
        for dual in (False, True):
            replay(c, wire(ops, rows, dual), len(ops), 251, dual)
    # z0=A+B, z1=z0+C and z2=B+C. z1-A equals z2. Every individual
    # equation sees at most one nonzero coordinate, so the pass stalls.
    ops = ((0, 1, 128, False), (2, 128, 129, False), (1, 2, 130, False))
    row = ((1, 1 << 129, 1, 0),)
    require(normalize(row, ops, 131) == row, "two-equation trap")
    stale = ((0, 1, 128, False), (0, 2, 0, False))
    require(not list(live(stale)), "operand overwritten")
    print("checked", count, "local triples, distance 256, signs, -32128 chain, stale slots and local trap")


def report(verbose=False, window=256):
    fields = "right scan total left terms commands refs opposite live".split()
    stats = defaultdict(Counter)
    all_picks = defaultdict(Counter)
    won = defaultdict(Counter)
    for count, c in enumerate(cases(), 1):
        results = compare(c, window=window)
        for cap in ("2", "4"):
            plain = ["single", "back", "signed", "signedback", "dict"+cap]
            mixed = ["med"+cap, "delta"+cap]
            if cap == "4":
                plain.append("dual4")
                mixed.extend(("dualmed4", "dualdelta4"))
            for key, choices in (("best"+cap, plain), ("pick"+cap, plain+mixed)):
                winner = min(choices, key=lambda k:(results[k]["total"], results[k]["left"]))
                results[key] = results[winner]
                all_picks[key][winner] += 1
        for key, v in results.items():
            for field in ("right", "scan", "total", "left", "terms", "commands"):
                require(isinstance(v[field], int), "integer price")
            for band in (c.band, "all"):
                stats[band,key].update(v)
            if verbose:
                print(c.name, key, *(v[f] for f in fields), v["table"])
        for cap in ("2", "4"):
            for a, b in (("med", "xor"), ("med", "dict"), ("pick", "best")):
                change = results[b+cap]["total"]-results[a+cap]["total"]
                won[a+cap,b+cap]["win" if change > 0 else "tie" if not change else "loss"] += 1
    require(count == 26 and stats["all","single"]["terms"] == 2066387, "development roster")
    print("band method", *fields)
    for band in ("difference", "light", "middle", "uniform", "sign", "group", "echo", "all"):
        for key in results:
            print(band, key, *(stats[band,key][f] for f in fields))
    for key, h in won.items():
        print("comparison", *key, dict(h))
    for key, h in all_picks.items():
        print("selected", key, dict(h))


if __name__ == "__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--fixtures", action="store_true")
    cli.add_argument("--verbose", action="store_true")
    cli.add_argument("--window", type=int, default=256)
    args = cli.parse_args()
    checks()
    if args.fixtures:
        report(args.verbose, args.window)
