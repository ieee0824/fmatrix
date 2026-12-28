"""Learn signed sums on an ordered ternary residual. Development panels only."""
from argparse import ArgumentParser
from array import array
from collections import Counter, defaultdict
from dataclasses import dataclass, replace
from hashlib import sha256
from heapq import heapify, heappop, heappush
from struct import iter_unpack, pack, unpack_from
from sys import byteorder

from trit_basis import members
from trit_pilot import cases, make, require

MAX_STEPS = 640
OFFSET = tuple(pack("<H", j*8) for j in range(512))


@dataclass(frozen=True)
class Residual:
    steps: tuple              # ((destination, ...), mode)
    columns: tuple            # bitplanes [positive, second positive, negative, second negative]
    h: int                    # number of bits per sign, one or two planes


def residual(c, steps, force2=False):
    g = len(steps)
    mask = [0]*c.k
    prev = (0,)*c.k
    doubles = False
    for i, (dst, mode) in enumerate(steps):
        row = c.rows[dst[0]]
        width = 0
        bit = 1 << i
        for j, val in enumerate(row):
            v = val - mode*prev[j]
            if v:
                width += abs(v)
                here = bit if v > 0 else bit << (2*g)
                mask[j] |= here
                if abs(v) == 2:
                    doubles = True
                    mask[j] |= here << g
        require(width <= 128, "path must bound the L1 of every residual")
        prev = row
    if not (doubles or force2):
        low = (1 << g)-1
        mask = [(v & low) | ((v >> g) & (low << g)) for v in mask]
    return Residual(steps, tuple(mask), g*(1+int(doubles or force2)))


def operations(r, compact):
    """Return match, consume, and double. A unit on plane two can move to one.

    In compact mode each coefficient is a stack of zero, one or two units.
    The count of each sign and hence every score can only decrease under
    consumption, so an old heap key is still an upper bound.
    """
    g, h = len(r.steps), r.h
    mask = (1 << h)-1
    first = ((1 << g)-1)*(1 + (1 << h))
    compact &= h == 2*g

    def swap(v):
        return (v >> h) | ((v & mask) << h)

    def match(a, b, same, minus):
        if same:
            require(compact and not minus, "invalid doubling")
            return (a >> g) & first
        return a & (swap(b) if minus else b)

    def consume(a, b, z, same, minus):
        if same:
            x = a ^ z ^ (z << g)
            return x, x
        x, y = a ^ z, b ^ (swap(z) if minus else z)
        if compact:
            x = ((x | (x >> g)) & first) | ((x & (x >> g) & first) << g)
            y = ((y | (y >> g)) & first) | ((y & (y >> g) & first) << g)
        return x, y

    def double(v):
        return (v >> g) & first if compact else 0
    return swap, match, consume, double


def discover(r, compact=True, limit=MAX_STEPS):
    """Choose by maximum hits. Tie by logical x, y, then addition first.

    A command is (physical x, physical y, minus, physical z, hits). Assign
    the lowest free slot after the two inputs have been consumed.
    """
    swap, match, consume, double = operations(r, compact)
    active = list(r.columns)
    slots = list(range(len(active)))
    free = ((1 << 512)-1) ^ sum(1 << j for j, v in enumerate(active) if v)

    def candidates(y):
        v = active[y]
        if v.bit_count() < 3:
            return
        opposite = swap(v)
        for x in range(y):
            a = active[x]
            if not a:
                continue
            plus = (a & v).bit_count()
            minus = (a & opposite).bit_count()
            if plus >= 3:
                yield -plus, x, y, False
            if minus >= 3:
                yield -minus, x, y, True
        count = double(v).bit_count()
        if count >= 3:
            yield -count, y, y, False

    queue = [e for j in range(len(active)) for e in candidates(j)]
    heapify(queue)
    trace = []
    while queue and len(trace) < limit:
        upper, x, y, minus = heappop(queue)
        u, v = active[x], active[y]
        z = match(u, v, x == y, minus)
        f = z.bit_count()
        if f < 3:
            continue
        if -f != upper:
            require(-f > upper, "unexpected score increase")
            heappush(queue, (-f, x, y, minus))
            continue
        a, b = consume(u, v, z, x == y, minus)
        px, py = slots[x], slots[y]
        if not a:
            free |= 1 << px
        if not b:
            free |= 1 << py
        if not free:
            break
        pz = (free & -free).bit_length()-1
        free ^= 1 << pz
        trace.append((px, py, minus, pz, f))
        slots.append(pz)
        active[x], active[y] = a, b
        active.append(z)
        if len(trace) < limit:
            for edge in candidates(len(active)-1):
                heappush(queue, edge)
    return tuple(trace)


def prefix(trace, slots, dual=False):
    """Best static total along the feasible prefix. Prefer fewer bytes on ties."""
    require(slots in (128, 256, 512) and (not dual or slots <= 256), "logical slots")
    hits = kept = best = 0
    for j, (x, y, _, z, f) in enumerate(trace, 1):
        if max(x, y, z) >= slots:
            break
        hits += f
        net = 4*hits - 11*j - 2*((j+7)//8) - 10 - dual
        if net >= best:
            best, kept = net, j
    return trace[:kept]


def materialize(r, trace, compact, alternate=False):
    """Replay only the accepted prefix. Each occurrence becomes one ID."""
    _, match, consume, _ = operations(r, compact)
    active = list(r.columns)
    lost = 0
    for x, y, minus, z, f in trace:
        u, v = active[x], active[y]
        common = match(u, v, x == y, minus)
        require(alternate or common.bit_count() == f, "replay frequency")
        active[x], active[y] = consume(u, v, common, x == y, minus)
        if z == len(active):
            active.append(0)
        require(0 <= z < len(active), "slot")
        lost |= active[z]
        active[z] = common
    g = len(r.steps)
    lists = [([], []) for _ in range(g)]
    mask = (1 << r.h)-1
    for slot, val in enumerate(active):
        for sign, v in enumerate((val & mask, val >> r.h)):
            for i in members(v):
                lists[i % g][sign].append(slot)
    if alternate:
        lost |= lost >> r.h
        if r.h == 2*g:
            lost |= lost >> g
        return lists, lost & ((1 << g)-1)
    require(not lost, "live overwrite")
    actual = sum(len(p)+len(n) for p, n in lists)
    require(actual+sum(e[-1] for e in trace) == sum(x.bit_count() for x in r.columns),
            "missing or duplicate occurrences")
    return lists, len(active)


def alternatives(c, r):
    """Other modes, using the same preceding true output and same destinations."""
    from trit_routes import bitrows
    bits = bitrows(c)
    paths = ([], [])
    x = y = 0
    for i, (dst, mode) in enumerate(r.steps):
        a, b = bits[dst[0]]
        options = ((0, (a | b).bit_count()),
                   (1, (x ^ a).bit_count() + (y ^ b).bit_count()),
                   (-1, (y ^ a).bit_count() + (x ^ b).bit_count()))
        valid = [s for s, t in options if s != mode and i and t <= 128]
        for k, path in enumerate(paths):
            path.append((dst, valid[k] if k < len(valid) else mode))
        x, y = a, b
    return tuple(residual(c, tuple(p), force2=True) for p in paths)


def tune(r, trace, trials):
    """Fixed physical command schedule. No alternative may lose a needed value."""
    lists, slots = materialize(r, trace, True)
    widths = [len(p)+len(n) for p, n in lists]
    chosen = list(r.steps)
    blocked = 0
    if trace:
        for trial in trials:
            new, lost = materialize(trial, trace, True, alternate=True)
            blocked += lost.bit_count()
            for j, (p, n) in enumerate(new):
                t = len(p)+len(n)
                if t < widths[j] and not (lost >> j) & 1:
                    lists[j], widths[j], chosen[j] = (p, n), t, trial.steps[j]
    needed = 0
    for pair in lists:
        for part in pair:
            for j in part:
                needed |= 1 << j
    kept = []
    for cmd in reversed(trace):
        x, y, _, z, _ = cmd
        if needed >> z & 1:
            kept.append(cmd)
            needed = (needed ^ (1 << z)) | (1 << x) | (1 << y)
    require(not needed >> len(r.columns), "unknown base slot")
    peak = max([len(r.columns)]+[1+e[3] for e in kept])
    require(peak <= slots, "table grew")
    return tuple(chosen), tuple(reversed(kept)), lists, peak, blocked


def words(trace, dual):
    out = bytearray()
    for x, y, minus, z, _ in trace:
        if dual:
            x, y, minus, z = 2*x, 2*y+minus, 0, 2*z
        out.extend(pack("<I", x | (y << 9) | (minus << 19) | (z << 23)))
    return out


def wire(r, trace, lists, route, dual):
    """Shape and number of commands are caller arguments. No row side data."""
    data = words(trace, dual)
    if route:
        data.extend(pack("<H", len(lists)))
    tags, ids = bytearray(), bytearray()
    counts = []
    for (dst, mode), (plus, minus) in zip(r.steps, lists, strict=True):
        p, n = len(plus), len(minus)
        require(p+n <= 128, "width")
        counts.append((p, n, mode, len(dst)))
        if route:
            flag = {0:2, 1:0, -1:1}[mode]
            for i, row in enumerate(dst):
                require(0 <= row < 4096, "destination")
                code = row | ((i+1 < len(dst)) << 13) | ((flag if i == 0 else 0) << 14)
                data.extend(pack("<H", code))
        if dual:
            tags.append(128-p-n)
            order = sorted([2*x for x in plus]+[2*y+1 for y in minus])
        else:
            tags.extend((128-p, 128-n))
            order = plus+minus
        for j in order:
            ids.extend(OFFSET[j])
    if route:
        ids[::2], ids[1::2] = ids[1::2], ids[::2]
        ids.reverse()
    data.extend(ids)
    data.extend(reversed(tags))
    return bytes(data), counts


def prepare(c):
    """Targets for the independent decoder, not read by the planner."""
    return tuple((sum(1 << j for j, x in enumerate(row) if x == 1),
                  sum(1 << j for j, x in enumerate(row) if x == -1)) for row in c.rows)


def negative(a):
    p, n, two, a0, a1, a2, a3 = a
    return n, p, two, -a0, -a1, -a2, -a3


def merge(a, b):
    """Sign-support arithmetic, with a third plane marking magnitude two."""
    p, n, two, a0, a1, a2, a3 = a
    q, m, double, b0, b1, b2, b3 = b
    both = (p | n) & (q | m)
    require(not ((p & m) | (n & q) | (both & (two | double))), "cancellation or triple")
    pos, neg, twice = p | q, n | m, two | double | both
    require((pos | neg).bit_count()+twice.bit_count() <= 128, "right term L1")
    return pos, neg, twice, a0+b0, a1+b1, a2+b2, a3+b3


def verify(c, target, data, commands, slots, route, dual):
    """Forget path, masks and logical IDs. Decode only physical command/data bytes."""
    table = []
    for j, values in enumerate(c.b):
        term = (1 << j, 0, 0, *values)
        table.append(term)
        if dual:
            table.append(negative(term))
    table.extend([None]*(slots*(1+dual)-len(table)))
    require(len(table) <= 512, "work size")
    overlap = 0
    for (word,) in iter_unpack("<I", data[:4*commands]):
        x, y, sub, z = word & 511, word >> 9 & 511, word >> 19 & 1, word >> 23
        require(not word & 0x740000 and max(x, y, z) < len(table), "command")
        require(not dual or (not sub and not ((x | z) & 1)), "dual command")
        a, b = table[x], table[y]
        require(a is not None and b is not None, "read before write")
        overlap += bool((a[0] | a[1]) & (b[0] | b[1]))
        value = merge(a, negative(b) if sub else b)
        table[z] = value
        if dual:
            table[z+1] = negative(value)
    lo, end = 4*commands, len(data)
    g = c.m
    if route:
        g, = unpack_from("<H", data, lo)
        lo += 2
    pos_end = lo + (2*c.m if route else 0)
    id_end = end - (2-dual)*g
    require(1 <= g <= c.m and pos_end <= id_end <= end, "step count")
    ids = array("H", data[pos_end:id_end])
    if byteorder != "little":
        ids.byteswap()
    offsets = reversed(ids) if route else iter(ids)
    heads = reversed(data[id_end:])
    seen = bytearray(c.m)
    p = n = v0 = v1 = v2 = v3 = 0
    for i in range(g):
        flag = data[lo+1] >> 6 if route else 2
        require(flag != 3 and (i or flag == 2), "bad initial control")
        if flag == 2:
            p = n = v0 = v1 = v2 = v3 = 0
        elif flag == 1:
            p, n, v0, v1, v2, v3 = n, p, -v0, -v1, -v2, -v3
        width = 0
        for sign in range(2-dual):
            t = 128-next(heads)
            width += t
            require(0 <= t and width <= 128, "body width")
            for _ in range(t):
                addr = next(offsets)
                require(not (addr & 7) and addr >> 3 < len(table), "unaligned or bad offset")
                value = table[addr >> 3]
                require(value is not None, "uninitialized position")
                plus, minus, twice, a0, a1, a2, a3 = value
                if sign:
                    plus, minus = minus, plus
                    v0 -= a0
                    v1 -= a1
                    v2 -= a2
                    v3 -= a3
                else:
                    v0 += a0
                    v1 += a1
                    v2 += a2
                    v3 += a3
                # A second positive or negative step must start at -1 or +1.
                require(not ((p & plus) | (n & minus) | (twice & ~(p | n))),
                        "coefficient outside ternary range")
                p, n = ((p & ~minus) | (plus & (~n | twice)),
                        (n & ~plus) | (minus & (~p | twice)))
        more = True
        while more:
            if route:
                require(lo < pos_end, "missing output position")
                code, = unpack_from("<H", data, lo)
                j, more = code & 8191, code & 8192
                lo += 2
            else:
                j, more = i, False
            require(j < c.m and not seen[j] and target[j] == (p, n), "coefficient row or copy")
            require((v0, v1, v2, v3) == c.expected[j], "numeric product")
            seen[j] = 1
    require(lo == pos_end and all(seen) and next(heads, None) is None and
            next(offsets, None) is None, "final cursor or coverage")
    return overlap


def run_plan(c, target, r, trace, *, compact, route, dual, sink=None, trials=None):
    from trit_joint_pipe import price
    changed = dropped = blocked = 0
    if trials is None:
        lists, slots = materialize(r, trace, compact)
    else:
        steps, kept, lists, slots, blocked = tune(r, trace, trials)
        changed = sum(x != y for x, y in zip(steps, r.steps, strict=True))
        dropped = len(trace)-len(kept)
        r = replace(r, steps=steps)
        trace = kept
    data, counts = wire(r, trace, lists, route, dual)
    overlap = verify(c, target, data, len(trace), slots, route, dual)
    if route and dual and not trace:
        from trit_review import packet
        require(data == packet(c, r.steps, "signed", True)[0], "unchanged route layout")
    st = dict(price(counts, len(trace), source="route" if route else "plain", dual=dual, slots=slots))
    require(st["left"] == len(data) and st["table"] == slots*8*(1+dual), "charge")
    p, n = sum(a for a, _, _, _ in counts), sum(b for _, b, _, _ in counts)
    require(st["terms"] == p+n, "term count")
    st.update(positive=p, negative=n, groups=len(counts), overlap=overlap,
              doubles=sum(x == y for x, y, _, _, _ in trace),
              merged=sum(v.bit_count() for v in r.columns)-p-n, hit_bound=int(len(trace)==MAX_STEPS),
              changed=changed, dropped=dropped, blocked=blocked)
    if sink is not None:
        sink.update(pack("<II", len(trace), len(data)))
        sink.update(data)
    return st


def compare(c, sink=None, *, retune=True):
    from trit_joint_review import path
    require(c.k == 128 and 1 <= c.m <= 4096, "development scope")
    target = prepare(c)
    plain = residual(c, tuple(((i,), 0) for i in range(c.m)))
    mix = residual(c, path(c))
    trials = alternatives(c, mix) if retune else ()
    result = {}

    def emit(key, r, trace, compact, dual=False):
        result[key] = run_plan(c, target, r, trace, compact=compact, route=(r is mix), dual=dual, sink=sink)
    emit("mix", mix, (), False, True)
    emit("mixsplit", mix, (), False)
    for name, r, compact in (("plain", plain, False), ("fixed", mix, False), ("joint", mix, True)):
        trace = discover(r, compact)
        if name == "joint":
            emit("dual2", r, prefix(trace, 128, True), compact, True)
        if name == "plain":
            for cap in (128, 256):
                emit("pdual"+str(cap//64), r, prefix(trace, cap, True), compact, True)
        for cap in (256, 512):
            ordered = prefix(trace, cap)
            emit(name+str(cap//128), r, ordered, compact)
            if name == "joint" and cap == 256:
                emit("dual4", r, ordered, compact, True)
                diff = result["joint2"]["total"] - result["dual4"]["total"]
                require(diff == 3*len(r.steps)-301-bool(ordered), "dual/split cost")
            if name == "joint" and retune:
                old = result[name+str(cap//128)]
                new = run_plan(c, target, r, ordered, compact=True, route=True,
                               dual=False, trials=trials, sink=sink)
                require(all(new[k] <= old[k] for k in ("terms", "table", "total", "left")),
                        "retune regression")
                result["tune"+str(cap//128)] = new
    return result


def synthetic(moves):
    """Explicit reset/advance steps for a sequence of small residual examples."""
    rows = []
    for d in moves:
        base = tuple(-v//2 if abs(v) == 2 else 0 for v in d)
        end = tuple(a+b for a, b in zip(base, d, strict=True))
        rows.extend((base+(0,)*(128-len(base)), end+(0,)*(128-len(base))))
    c = make("hand", "unit", rows, 113)
    return c, residual(c, tuple(((i,), i % 2) for i in range(len(rows))))


def small():
    for moves, expected in (
            ([(2, 1, 1)]*5+[(1, 1, 0)]*3+[(1, 0, 1)]*3, (935, 915)),
            ([(2, 1, 0)]*3+[(2, 0, 1)]*3+[(1, 1, 0)]*2+[(1, 0, 1)]*2, (884, 887)),
            ([(2,)]*6, (658, 657))):
        c, r = synthetic(moves)
        for compact, total in enumerate(expected):
            trace = prefix(discover(r, bool(compact)), 256)
            value = run_plan(c, prepare(c), r, trace, compact=bool(compact), route=True, dual=False)
            require(value["total"] == total, "compact comparison")
    # Slot 0 is overwritten with e0+e1. Reusing the previous e1 output
    # would need e0 alone, which is no longer available.
    c = make("blocked", "unit", [(0, 1)+(0,)*126, (1, 1)+(0,)*126], 11)
    r = residual(c, (((0,), 0), ((1,), 0)))
    trace = ((0, 1, False, 0, 1),)
    steps, kept, _, _, blocked = tune(r, trace, alternatives(c, r))
    require(steps == r.steps and trace == kept and blocked, "lost singleton")
    require(all(t.h == 2*len(t.steps) for t in alternatives(c, r)), "forced two layers")
    run_plan(c, prepare(c), r, trace, compact=True, route=True, dual=False)
    c = make("max", "unit", [(1,)*128, (-1,)*128, (1,)*128, (0,)*128], 19)
    r = residual(c, (((0, 2), 0), ((1,), -1), ((3,), 0)))
    require(c.expected[0][2] == -16384 and c.expected[1][2] == 16384, "int8 edge")
    for dual in (False, True):
        run_plan(c, prepare(c), r, (), compact=False, route=True, dual=dual)
    # Once an entire two-unit residual becomes a single expression, its
    # sign, overlap and possible aliases must also survive a dual encoding.
    c, r = synthetic([(-2, 2), (2, -2)]*5)
    for dual in (False, True):
        cmds = prefix(discover(r), 256, dual)
        run_plan(c, prepare(c), r, cmds, compact=True, route=True, dual=dual)
    print("checked overlapping terms, greedy loss, stale slots, sign, copies and extreme lanes")


def report(verbose=False):
    sink = sha256()
    sums, wins, peaks = defaultdict(Counter), defaultdict(Counter), Counter()
    names = (("joint2", "fixed2"), ("joint4", "fixed4"), ("joint2", "mix"), ("joint4", "mix"),
             ("joint2", "plain2"), ("joint4", "plain4"), ("tune2", "joint2"), ("tune4", "joint4"))
    count = 0
    for c in cases():
        sink.update(c.name.encode()+b"\0")
        stats = compare(c, sink)
        count += 1
        for label in ("all", c.band):
            for key, values in stats.items():
                totals = sums[label, key]
                totals.update(values)
                peaks[label, key] = max(peaks[label, key], values["table"])
                totals.update(rows=c.m, cases=1)
            for first, other in names:
                d = stats[first]["total"] - stats[other]["total"]
                wins[label, first, other]["win" if d < 0 else "tie" if not d else "loss"] += 1
            for cap in ("2", "4"):
                controls = ["mix", "plain"+cap, "pdual"+cap]
                best = min(controls, key=lambda k: stats[k]["total"])
                combined = min(controls+["dual"+cap, "tune"+cap], key=lambda k: stats[k]["total"])
                sums[label, "gate"+cap].update(control=stats[best]["total"], total=stats[combined]["total"],
                                                left=stats[combined]["left"], improved=int(combined != best))
        if verbose:
            print(c.name, *(k+"="+str(v["total"]) for k, v in stats.items()))
    require(count == 26 and sums["all", "mix"]["rows"] == 34738, "roster")
    keys = ("commands", "terms", "right", "scan", "total", "left", "overlap", "doubles",
            "changed", "dropped", "blocked", "hit_bound")
    print("band method peak_B", *keys)
    for key, values in sorted(sums.items()):
        band, k = key
        if k.startswith("gate"):
            if band in ("all", "difference"):
                print(band, k, dict(values))
        elif band in ("all", "difference") or k in ("plain2", "mix", "fixed2", "joint2", "tune2", "tune4"):
            print(band, k, peaks[key], *(values[f] for f in keys))
    for key, results in sorted(wins.items()):
        if key[0] in ("all", "difference"):
            print(*key, *(results[f] for f in ("win", "tie", "loss")))
    print("wire SHA256", sink.hexdigest())


if __name__ == "__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--fixtures", action="store_true")
    cli.add_argument("--verbose", action="store_true")
    args = cli.parse_args()
    small()
    if args.fixtures:
        report(args.verbose)
