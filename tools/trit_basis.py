"""Ternary CSE over signs, physical packet verification and static A32 counts."""
from argparse import ArgumentParser
from collections import Counter, defaultdict
from dataclasses import dataclass
from hashlib import sha256
from heapq import heapify, heappop, heappush
from struct import pack, unpack_from

from trit_pilot import cases, make, require

HALF, BANK, PLAIN, ORIGIN, PARENT, REUSE2, REUSE4 = 1, 2, 4, 8, 16, 32, 64
BITS = tuple(tuple(i for i in range(8) if n >> i & 1) for n in range(256))
H = tuple(pack("<H", i*8) for i in range(512))
FIXTURE_SHA = "6a6698e118e1b004e43654167a7489968810aee7a9595eeabb0bcad6f5648396"


@dataclass(frozen=True)
class State:
    m: int
    k: int
    height: int
    columns: tuple      # bit i is positive, bit height+i negative
    program: tuple      # x<y means x+y; x>y means y-x
    hits: tuple
    parents: tuple      # distance or zero for a literal
    kind: int = 0
    reuse: int = 0      # after this many slots, encode z explicitly
    flips: int = 0      # explicit commands creating the opposite orientation


def original(c, kind=0):
    """A second virtual copy carries the second unit of an absolute 2."""
    if kind == PARENT:
        from trit_sparse import references
        selected = references(c.rows, lookback=256, full=True)
    else:
        selected = ((-1, row) for row in c.rows)
    h = c.m * (2 if kind == PARENT else 1)
    cols = [0]*c.k
    parents = []
    for i, (p, row) in enumerate(selected):
        positive = 1 << i
        negative = positive << h
        parents.append(0 if p < 0 else i-p)
        for j, a in enumerate(row):
            if kind == ORIGIN:
                require(a != 0, "origin requires signs only")
                if a == 1:
                    cols[j] |= positive
            elif a:
                bit = negative if a < 0 else positive
                cols[j] |= bit
                if abs(a) == 2:
                    cols[j] |= bit << c.m
    return State(c.m, c.k, h, tuple(cols), (), (), tuple(parents), kind)


def grow(s, limits=(256, 512), *, differences=True, threshold=4, live_limit=None):
    """Lazy exact greedy. Older pending scores are upper bounds, never lower."""
    k, h = s.k, s.height
    mask = (1 << h)-1
    def reverse(v):
        return (v >> h) | ((v & mask) << h)
    pos = list(s.columns)
    neg = [reverse(v) for v in pos]
    hits, program, queue = [], [], []
    def candidates(y):
        a, b = pos[y], neg[y]
        if a.bit_count() < threshold:
            return
        for x in range(y):
            v = pos[x]
            if not v:
                continue
            score = (v & a).bit_count()
            if score >= threshold:
                yield -score, x, y, False
            if differences:
                score = (v & b).bit_count()
                if score >= threshold:
                    yield -score, x, y, True
    for y in range(k):
        queue.extend(candidates(y))
    heapify(queue)
    live = sum(bool(v) for v in pos)
    for limit in limits:
        require(k <= limit, "table")
        while len(pos) < limit and queue:
            old, x, y, sub = heappop(queue)
            same = pos[x] & (neg[y] if sub else pos[y])
            f = same.bit_count()
            if f < threshold:
                continue
            if -f != old:
                require(-f > old, "monotonicity")
                heappush(queue, (-f, x, y, sub))
                continue
            inverse = reverse(same)
            pos[x] ^= same
            neg[x] ^= inverse
            pos[y] ^= inverse if sub else same
            neg[y] ^= same if sub else inverse
            pos.append(same)
            neg.append(inverse)
            hits.append(f)
            program.append((y, x) if sub else (x, y))
            live += 1 - (not pos[x]) - (not pos[y])
            if live_limit is not None and live > live_limit:
                require(limit == limits[-1], "live stop")
                break
            if len(pos) < limits[-1]:
                for e in candidates(len(pos)-1):
                    heappush(queue, e)
        yield State(s.m, k, h, tuple(pos), tuple(program), tuple(hits),
                    s.parents, s.kind)


def reuse_slots(s, long, cap):
    """Replay a fixed logical trace, freeing last-use slots before the write.

    An ID is live exactly while a row still contains it. When a subtraction
    has its operands swapped in physical order, flip the new column's sign.
    """
    require(s.kind == 0 and cap in (256, 512), "recycle mode")
    if len(long.columns) <= cap:
        return long
    h = s.height
    mask = (1 << h)-1
    def reverse(v):
        return (v >> h) | ((v & mask) << h)
    active = list(s.columns)
    free = sum(1 << i for i, v in enumerate(active) if not v)
    slots = list(range(s.k))
    signs = [False]*s.k
    commands, flips = [], 0
    for u, v in long.program:
        sub = u > v
        x, y = (v, u) if sub else (u, v)
        px, py = slots[x], slots[y]
        common = active[x] & (reverse(active[y]) if sub else active[y])
        require(common and px != py, "live sources")
        a = active[x] ^ common
        b = active[y] ^ (reverse(common) if sub else common)
        if not a:
            free |= 1 << px
        if not b:
            free |= 1 << py
        if len(active) < cap:
            slot = len(active)
            sign = False
            commands.append((u, v))
        else:
            if not free:
                break
            slot = (free & -free).bit_length()-1
            free ^= 1 << slot
            minus = sub ^ signs[x] ^ signs[y]
            sign = signs[x] ^ (minus and px > py)
            flips += sign
            if (px > py) != minus:
                px, py = py, px
            commands.append((px, py, slot))
        signs.append(sign)
        slots.append(slot)
        active[x], active[y] = a, b
        active.append(common)
    physical = [0]*cap
    for v, slot, opposite in zip(active, slots, signs, strict=True):
        if v:
            require(not physical[slot], "live slot collision")
            physical[slot] = reverse(v) if opposite else v
    return State(s.m, s.k, h, tuple(physical), tuple(commands),
                 long.hits[:len(commands)], s.parents, 0, cap if len(active) > cap else 0, flips)


def members(v):
    for b, octet in enumerate(v.to_bytes((v.bit_length()+7)//8, "little")):
        for j in BITS[octet]:
            yield b*8+j


def wire(s, *, half=True, plain=False, bank=False):
    """Byte-for-byte left including shape, layout, every command, and rows."""
    kind = s.kind
    require(not plain or not (s.program or kind), "plain mode")
    require(not bank or not (half or plain or kind), "bank mode")
    require(kind != PARENT or half, "reference mode")
    flags = kind | HALF*half | BANK*bank | PLAIN*plain
    if s.reuse:
        flags |= REUSE2 if s.reuse == 256 else REUSE4
    out = bytearray(pack("<BBHH", flags, s.k, s.m, len(s.program)))
    base = int(kind == ORIGIN)
    for cmd in s.program:
        if half or bank:
            for v in cmd:
                out.extend(H[v+base])
        else:
            out.extend(v+base for v in cmd)
    one = plain or kind == ORIGIN
    parts = 1 if one else 4 if bank else 2
    bins = [[bytearray() for _ in range(s.m)] for _ in range(parts)]
    mask = (1 << s.height)-1
    for j, v in enumerate(s.columns):
        for negative, rows in enumerate((v & mask, v >> s.height)):
            if not rows:
                continue
            a = 2*j+negative if plain else j+base
            key = 0 if one else 2*(a >> 8 if bank else 0)+negative
            if half:
                code = H[a]
            else:
                require(bank or a < 256, "byte overflow")
                code = bytes((a & 255,))
            targets = bins[key]
            for i in members(rows):
                targets[i % s.m].extend(code)
    for i, row in enumerate(zip(*bins, strict=True)):
        if kind == PARENT:
            out.extend(pack("<H", s.parents[i]))
        if bank:
            # Each byte range follows its own tag. Keeping all four tags
            # live would leave insufficient registers for the high base.
            for segment in row:
                out.append(128-len(segment))
                out.extend(segment)
            continue
        for segment in row:
            tag = 128-(len(segment) >> half)
            if half and one:
                out.extend(pack("<H", tag))
            else:
                out.append(tag)
        for segment in row:
            out.extend(segment)
    return bytes(out)


def decode(data, b):
    """Read the wire stream. Pack bounded sums in an unbounded Python integer."""
    flags, k, m, d = unpack_from("<BBHH", data)
    half, bank = bool(flags & HALF), bool(flags & BANK)
    direct, centered, refs = (bool(flags & flag) for flag in (PLAIN, ORIGIN, PARENT))
    reuse = 256 if flags & REUSE2 else 512 if flags & REUSE4 else 0
    one = direct or centered
    parts = 1 if one else 4 if bank else 2
    require(k == len(b), "right height")
    raw = [sum(x << (20*i) for i, x in enumerate(r)) for r in b]
    if direct:
        table = [z for x in raw for z in (x, -x)]
    elif centered:
        table = [-sum(raw)] + [2*x for x in raw]
    else:
        table = raw.copy()
    start = 6
    for _ in range(d):
        if half or bank:
            x, y = unpack_from("<HH", data, start)
            start += 4
            require((x | y) % 8 == 0, "pair alignment")
            x, y = x >> 3, y >> 3
        else:
            x, y = data[start:start+2]
            start += 2
        require(x != y and max(x, y) < len(table), "pair topology")
        value = table[y]+table[x] if x < y else table[y]-table[x]
        if reuse and len(table) == reuse:
            if half or bank:
                z, = unpack_from("<H", data, start)
                start += 2
                require(z % 8 == 0, "destination alignment")
                z >>= 3
            else:
                z = data[start]
                start += 1
            table[z] = value
        else:
            table.append(value)
    require(len(table) <= (512 if half or bank else 256), "table limit")
    previous, output = [], []
    for i in range(m):
        acc = table[0] if centered else 0
        if refs:
            p, = unpack_from("<H", data, start)
            start += 2
            require(p <= min(i, 256), "forward reference")
            if p:
                acc = previous[i-p]
        if not bank:
            tags = data[start:start+parts]
            start += 2 if half and one else parts
        for part in range(parts):
            if bank:
                tag = data[start]
                start += 1
            else:
                tag = tags[part]
            require(tag <= 128, "length")
            n = 128-tag
            if not n:
                continue
            end = start+n*(1+half)
            if half:
                vals = unpack_from("<"+str(n)+"H", data, start)
                subtotal = sum(table[v >> 3] for v in vals)
            else:
                offset = (part >> 1) << 8
                subtotal = sum(table[v+offset] for v in data[start:end])
            acc += -subtotal if part & 1 else subtotal
            start = end
        previous.append(acc)
        lanes = []
        for _ in range(4):
            val = ((acc+(1 << 19)) & ((1 << 20)-1))-(1 << 19)
            require(abs(val) <= k*128, "answer range")
            lanes.append(val)
            acc = (acc-val) >> 20
        require(acc == 0, "upper bits")
        output.append(tuple(lanes))
    require(start == len(data), "trailing data")
    return tuple(output)


def evaluate(c, s, *, half=True, plain=False, bank=False, dump=None):
    data = wire(s, half=half, plain=plain, bank=bank)
    require(decode(data, c.b) == c.expected, "decoded product "+c.name)
    if dump is not None:
        dump.update(pack("<I", len(data)))
        dump.update(data)
    m, k, d = s.m, s.k, len(s.program)
    centered = s.kind == ORIGIN
    one = plain or centered
    parts = 1 if one else 4 if bank else 2
    slots = s.reuse or (2*k if plain else k+d+centered)
    suffix = k+d-slots if s.reuse else 0
    terms = sum(x.bit_count() for x in s.columns)
    refs = sum(p != 0 for p in s.parents)
    step = 4 if half or bank else 2
    require(len(data) == 6 + d*step + suffix*(step//2) + (parts+(one and half)+2*(s.kind==PARENT))*m
            + (1+half)*terms, "size")
    require(slots <= (512 if half or bank else 256), "physical size")
    # Four common header loads. Fixed k is unrolled, the pair loop counts
    # CMP/BEQ once. Negative slots and the shifted origin need initialization.
    right = 4 + (6*k+1 if plain else 8*k+4 if centered else 4*k)
    if not plain:
        right += 2 + d*(12 if step == 4 else 14)
    if suffix:
        right += 2 + suffix*(1 if step == 4 else 2)
    scan = (1 if bank else 0) + m*(7+(1 if centered else 2)+(2 if half else 3)*parts)
    if s.kind == PARENT:
        scan += 3*m + 3*refs
    scan += terms*(4 if half else 5)
    return dict(left=len(data), table=8*slots, terms=terms, commands=d,
                differences=sum(cmd[0]>cmd[1] for cmd in s.program), hits=sum(s.hits),
                suffix=suffix, flips=s.flips,
                right=right, scan=scan, total=right+scan, refs=refs)


def compare(c, include_refs=True, dump=None):
    out = {}
    def add(key, s, **options):
        out[key] = evaluate(c, s, **options, dump=dump)
    s = original(c)
    add("plain", s, plain=True)
    add("plainbyte", s, half=False, plain=True)
    add("single", s)
    just_sum, = grow(s, (256,), differences=False)
    add("sum2", just_sum)
    a, b, long = grow(s, (256, 512, 1024), live_limit=512)
    add("pair2", a)
    add("pair4", b)
    add("byte2", a, half=False)
    add("byte4", b, half=False, bank=True)
    small, large = (reuse_slots(s, long, cap) for cap in (256, 512))
    add("reuse2", small)
    add("reuse4", large)
    add("reusebyte2", small, half=False)
    add("reusebyte4", large, half=False, bank=True)
    for old, new in (("pair2", "reuse2"), ("pair4", "reuse4"), ("byte2", "reusebyte2")):
        extra = out[new]["suffix"]
        require(out[old]["total"]-out[new]["total"] >= 3*extra-2*bool(extra) and
                out[old]["left"]-out[new]["left"] >= extra, "recycle bound")
    for name in ("reuse2", "reuse4"):
        v = out[name]
        e = v["suffix"]
        delta = 2*c.m + 1 - 2*c.k + 12*v["commands"] + e + 2*bool(e) - 4*v["hits"]
        require(delta == v["total"]-out["plain"]["total"], "plain gate")
    if include_refs:
        r = original(c, PARENT)
        add("ref0", r)
        a, b = grow(r)
        add("ref2", a)
        add("ref4", b)
    if all(all(row) for row in c.rows):
        z = original(c, ORIGIN)
        a, b = grow(z, (255, 511), differences=False)
        add("binary2", a)
        add("binary4", b)
    return out


def checks():
    from random import Random
    from trit_pilot import generated
    rng = Random(671)
    # Verify the lazy heap against exhaustive rescoring, including sign,
    # command order, and all terminal masks on small adversarial panels.
    for test in range(25):
        k = 1+test%7
        rows = [tuple(rng.randint(-1, 1) for _ in range(k)) for _ in range(11)]
        c = make("small", "unit", rows, test)
        for kind in (0, PARENT):
            s = original(c, kind)
            fitted, = grow(s, (k+13,), threshold=2)
            h = s.height
            mask = (1 << h)-1
            def swap(v):
                return (v >> h) | ((v & mask) << h)
            active = list(s.columns)
            while len(active) < k+13:
                score, x, y, sub = min(
                    ((-(v & w).bit_count(), x, y, sub)
                     for x, v in enumerate(active)
                     for y in range(x+1, len(active))
                     for sub, w in enumerate((active[y], swap(active[y])))),
                    default=(0, 0, 0, 0))
                if score > -2:
                    break
                require(fitted.program[len(active)-k] == ((y,x) if sub else (x,y)), "heap choice")
                common = active[x] & (swap(active[y]) if sub else active[y])
                active[x] ^= common
                active[y] ^= swap(common) if sub else common
                active.append(common)
            require(tuple(active) == fitted.columns, "greedy terminal masks")
            require(sum(fitted.hits)+sum(x.bit_count() for x in active) ==
                    sum(x.bit_count() for x in s.columns), "conservation")
            evaluate(c, fitted)

    # The tempting difference f=6 prevents two independent sums f=5.
    rows = [(1,-1,1,0)]*3+[(1,-1,0,-1)]*3+[(1,0,1,0)]*2+[(0,-1,0,-1)]*2
    compare_bad = compare(make("trap", "unit", rows, 5))
    require(compare_bad["pair2"]["hits"] == 6 and compare_bad["sum2"]["hits"] == 10 and
            compare_bad["pair2"]["total"] == compare_bad["sum2"]["total"]+4, "greedy trap")
    # Strength of sharing: two positive and two negative occurrences.
    opposite = compare(make("opposite", "unit", [(1,-1), (-1,1)]*2, 7))
    require(opposite["pair2"]["hits"] == 4 and opposite["sum2"]["hits"] == 0, "negation reuse")
    compare(make("single", "unit", [(0,), (1,), (-1,)], 0))
    compare(make("empty", "unit", [(0,)*128], 0))
    extrema = make("signed", "unit", [(1,)*128, (-1,)*128, (-1,)+(1,)*127], 2)
    require(extrema.expected[0][2] == -16384 and extrema.expected[1][2] == 16384, "signed bound")
    require(original(extrema, PARENT).parents[-1] == 2, "difference with a double")
    compare(extrema)
    c = make("reload", "unit", generated("sign", 72, 613), 2)
    s = original(c)
    long, = grow(s, (650,), live_limit=512)
    for cap in (256, 512):
        fitted = reuse_slots(s, long, cap)
        require(fitted.reuse == cap and (cap != 256 or fitted.flips > 0), "slot reuse")
        evaluate(c, fitted)
        evaluate(c, fitted, half=False, bank=cap == 512)
    print("checked lazy greedy, greedy trap, opposite signs, width 0/128, -128 and parent doubles")


def report(verbose=False):
    digest = sha256()
    stats = defaultdict(Counter)
    wins = defaultdict(Counter)
    gates = defaultdict(Counter)
    comparisons = (("pair2","plain"), ("pair2","sum2"), ("pair4","pair2"),
                   ("ref2","ref0"), ("ref2","pair2"), ("ref4","ref2"), ("byte2","plainbyte"),
                   ("reuse2","pair2"), ("reuse4","pair4"), ("reusebyte2","byte2"))
    count = 0
    for c in cases():
        count += 1
        digest.update(c.name.encode()+b"\0")
        all_stats = compare(c, dump=digest)
        for group in ("all", c.band):
            for name, v in all_stats.items():
                stats[group, name].update(v)
                stats[group, name].update(cases=1, rows=c.m)
            for name, ref in comparisons:
                diff = all_stats[name]["total"]-all_stats[ref]["total"]
                wins[group, name, ref]["won" if diff < 0 else "lost" if diff else "tied"] += 1
            for budget in ("2", "4"):
                keys = ("plain", "reuse"+budget, "ref"+budget, "binary"+budget)
                for limit in (2, 4):
                    picked = min((q for q in keys[:limit] if q in all_stats),
                                 key=lambda q: all_stats[q]["total"])
                    gates[group, budget, limit].update(
                        {"total": all_stats[picked]["total"], "left": all_stats[picked]["left"], picked: 1})
        if verbose:
            for name, v in all_stats.items():
                print(c.name, name, *(v[t] for t in ("total", "terms", "left", "table", "commands")))
    require(count == 26 and stats["all", "plain"]["rows"] == 34738, "roster")
    keys = "cases rows commands differences terms hits left right scan total refs suffix flips".split()
    print("band method", *keys)
    for (band, name), st in sorted(stats.items()):
        print(band, name, *(st[f] for f in keys))
    for (group, name, ref), counts in sorted(wins.items()):
        if group in ("all", "difference"):
            print(group, name, ref, *(counts[label] for label in ("won", "tied", "lost")))
    for (group, budget, limit), counts in sorted(gates.items()):
        if group in ("all", "difference"):
            print("gate", group, budget, limit, dict(counts))
    require(digest.hexdigest() == FIXTURE_SHA, "changed wire streams")
    print("all wire sha256", digest.hexdigest())


if __name__ == "__main__":
    ap = ArgumentParser(description=__doc__)
    ap.add_argument("--fixtures", action="store_true")
    ap.add_argument("--verbose", action="store_true")
    opts = ap.parse_args()
    checks()
    if opts.fixtures:
        report(opts.verbose)
