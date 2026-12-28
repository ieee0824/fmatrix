"""Six ternary row streams for the same route reader, with independent verification."""
from argparse import ArgumentParser
from collections import Counter, defaultdict
from csv import DictReader
from hashlib import sha256
from itertools import product
from struct import pack, unpack_from

from trit_pilot import ROOT, cases, make, require
from trit_review import packet, plan

METHODS = ("unique", "path2", "path4", "straight", "step2", "step4")
VARIANTS = ("join", "fold", "fwd", "turn", "flat", "mix")
PROBES = tuple(v+cap for v in VARIANTS for cap in ("2", "4"))


def straight_steps(rows, wide):
    """Retain input order. Break ties by reset, +previous, -previous."""
    result = []
    previous = None
    for i, row in enumerate(rows):
        mode = 0
        if previous is not None:
            score = [0, 0, 0]
            for x, y in zip(previous, row, strict=True):
                score[0] += y != 0
                score[1] += (x != y) if wide else abs(x - y)
                score[2] += (-x != y) if wide else abs(x + y)
            mode = (0, 1, -1)[score.index(min(score))]
        result.append(([i], mode))
        previous = row
    return result


def routes(c):
    """Each bytes value includes the 2-byte representative count read by Go."""
    require(c.k == 128 and 1 <= c.m <= 4096 and len(c.rows) == c.m, "route shape")
    groups = defaultdict(list)
    for i, row in enumerate(c.rows):
        groups[row].append(i)
    paths = {
        "unique": [(dest, 0) for dest in groups.values()],
        "path2": plan(c, False),
        "path4": plan(c, True),
        "straight": [([i], 0) for i in range(c.m)],
        "step2": straight_steps(c.rows, False),
        "step4": straight_steps(c.rows, True),
    }
    return {name: packet(c, path, "wide" if name.endswith("4") else "signed", True)[0]
            for name, path in paths.items()}


def decode(c, name, data, *, trace=None):
    """Decode without access to the path. Return (width, mode, copies) per group.

    Nodes of the path are recovered solely from the position stream.
    trace is an optional mutable list of tuples of destinations.
    """
    require(name in METHODS + PROBES and c.k == 128 and 1 <= c.m <= 4096, "method and shape")
    wide = name.endswith("4")
    require(len(data) >= 3 + 2*c.m, "header")
    n, = unpack_from("<H", data)
    stop = 2 + 2*c.m
    hi = len(data) - n
    require(1 <= n <= c.m and hi >= stop and not hi % 2, "widths and offsets")
    # Natural B order -> packed ARM lane order. The input sign is extended
    # before either negation or doubling (in particular -(-128) == 128).
    lane = (0, 2, 1, 3)
    steps = (1, -1, 2, -2) if wide else (1, -1)
    table = [tuple(d * b[k] for k in lane) for b in c.b for d in steps]
    seen = bytearray(c.m)
    src = [0]*128
    acc = [0]*4
    lo = 2
    hist = []
    for g in range(n):
        require(lo < stop, "missing destination")
        flags = data[lo+1] >> 6
        require(flags != 3 and (g or flags == 2), "initial value")
        mode = (1, -1, 0)[flags]
        t = 128 - data[-1-g]
        require(0 <= t <= 128 and hi - 2*t >= stop, "term count")
        if mode != 1:
            src = [mode * x for x in src]
            acc = [mode * y for y in acc]
        previous, last = -1, None
        for _ in range(t):
            hi -= 2
            offset, = unpack_from("<H", data, hi)
            slot, gap = divmod(offset, 8)
            require(gap == 0 and slot < len(table), "byte offset")
            j, r = divmod(slot, len(steps))
            # signed may represent a change of two by two identical terms.
            require(j > previous or (j == previous and not wide and offset == last),
                    "column order")
            previous, last = j, offset
            src[j] += steps[r]
            require(abs(src[j]) <= 1, "intermediate coefficient")
            for k, v in enumerate(table[slot]):
                acc[k] += v
                require(-32768 <= acc[k] <= 32767, "signed halfword")
        row = tuple(src)
        answer = tuple(acc[k] for k in lane)
        dest = []
        while True:
            require(lo < stop, "unfinished copies")
            word, = unpack_from("<H", data, lo)
            lo += 2
            i = word & 0x1fff
            require(i < c.m and not seen[i], "destination")
            require(not dest or (word < 0x4000 and dest[-1] < i), "copy order")
            require(row == c.rows[i] and answer == c.expected[i], "row or output")
            seen[i] = 1
            dest.append(i)
            if not word & 0x2000:
                break
        hist.append((t, mode, len(dest)))
        if trace is not None:
            trace.append(tuple(dest))
    require(lo == stop == hi and all(seen), "final position")
    return hist


def bitrows(c):
    """Independent metric on the two sign supports, for planning audits only."""
    return [(sum(1 << j for j, x in enumerate(r) if x == 1),
             sum(1 << j for j, x in enumerate(r) if x == -1)) for r in c.rows]


def transition(a, b, wide):
    pos, neg = a
    p, n = b
    plus, minus = pos ^ p, neg ^ n
    invp, invn = pos ^ n, neg ^ p
    direct = (p | n).bit_count()
    keep = (plus | minus).bit_count() if wide else plus.bit_count() + minus.bit_count()
    flip = (invp | invn).bit_count() if wide else invp.bit_count() + invn.bit_count()
    if direct <= min(keep, flip):
        return direct, 0
    return (keep, 1) if keep <= flip else (flip, -1)


def audit(bits, name, hist, trace):
    """Check the independently decoded controls and either permitted source."""
    wide = name.endswith("4")
    prev, panel = (0, 0), -1
    grouped = set()
    for i, ((t, mode, copies), dest) in enumerate(zip(hist, trace, strict=True)):
        j = dest[0]
        if name in ("unique", "straight"):
            prev = (0, 0)
        if name.startswith("path"):
            block = j // 256
            require(panel <= block == dest[-1] // 256, "panel")
            if block != panel:
                grouped.clear()
                prev, panel = (0, 0), block
        if name in ("unique", "path2", "path4"):
            require(bits[j] not in grouped, "ungrouped duplicate")
            grouped.add(bits[j])
        else:
            require(dest == (i,), "input order")
        require((t, mode) == transition(prev, bits[j], wide) and copies == len(dest),
                "choice of source")
        prev = bits[j]


def probes(c):
    """Twelve separate diagnostics. The six original streams are unchanged."""
    require(c.k == 128 and 1 <= c.m <= 4096 and len(c.rows) == c.m, "probe shape")
    traces = {"straight": [(i,) for i in range(c.m)]}
    for cap in ("2", "4"):
        traces["path"+cap] = [tuple(dst) for dst, _ in plan(c, cap == "4")]
    return _probes(c, bitrows(c), traces)


def _probes(c, bits, traces):
    result = {}
    for global_merge in (False, True):
        # Every representative keeps its raw row index so that its first
        # occurrence, rather than the DP ordering, owns all later copies.
        owners = {}
        buckets = defaultdict(list)
        for i, row in enumerate(bits):
            key = (0 if global_merge else i//256, row)
            buckets[owners.setdefault(key, i)].append(i)
        blocks = [defaultdict(list) for _ in range((c.m+255)//256)]
        for method in ("straight", "path2", "path4"):
            for dest in traces[method]:
                i = dest[0]
                if i in buckets:
                    blocks[i//256][method].append(i)
        for cap in ("2", "4"):
            kinds = ("fold", "flat", "mix") if global_merge else ("join", "fwd", "turn")
            for kind in kinds:
                result[kind+cap] = _schedule(c, bits, buckets, blocks, kind, cap)
    return {name:result[name] for name in PROBES}


def _schedule(c, bits, buckets, blocks, kind, cap):
    """Keep one cost per final node choice. Break exact ties by insertion order."""
    wide = cap == "4"
    switch = kind not in ("join", "fold")
    reverse = kind in ("turn", "mix")
    prev = [(0, (0, 0))]
    layers = []
    for block in blocks:
        if not block:
            continue
        options = {}
        keys = ("straight", "path2", "path4") if switch else ("path"+cap,)
        for key in keys:
            options[tuple(block[key])] = None
        if reverse:
            for key in keys:
                options[tuple(reversed(block[key]))] = None
        layer, scores = [], []
        for order in options:
            start = bits[order[0]]
            cost, parent = min((v + transition(tail, start, wide)[0], j)
                               for j, (v, tail) in enumerate(prev))
            for i, j in zip(order, order[1:]):
                cost += transition(bits[i], bits[j], wide)[0]
            layer.append((parent, order))
            scores.append((cost, bits[order[-1]]))
        layers.append(layer)
        prev = scores
    terms, node = min((v, j) for j, (v, _) in enumerate(prev))
    route = []
    for layer in reversed(layers):
        node, order = layer[node]
        route.append(order)
    path, origin = [], (0, 0)
    for order in reversed(route):
        for i in order:
            row = bits[i]
            path.append((buckets[i], transition(origin, row, wide)[1]))
            origin = row
    data, n = packet(c, path, "wide" if wide else "signed", True)
    require(n == len(buckets) and len(data) == 2 + 2*c.m + n + 2*terms, "mixed charge")
    return data


def inspect(c, diagnostics=False, prices=False):
    streams = routes(c)
    bits = bitrows(c)
    traces, costs = {}, {}
    for name in METHODS + (PROBES if diagnostics else ()):
        wide = name.endswith("4")
        if name == PROBES[0]:
            streams.update(_probes(c, bits, traces))
        data = streams[name]
        trace = traces[name] = []
        h = decode(c, name, data, trace=trace)
        if name in METHODS:
            audit(bits, name, h, trace)
        else:
            origin = (0, 0)
            for dest, (length, mode, _) in zip(trace, h, strict=True):
                row = bits[dest[0]]
                require(transition(origin, row, wide) == (length, mode), "probe transition")
                origin = row
        n, t = len(h), sum(v[0] for v in h)
        require(len(data) == 2+2*c.m+n+2*t, "payload length")
        scan = 7 + 19*n + 5*(c.m-n) + 4*t
        table = 1203 if wide else 616
        if prices:
            from trit_route_words import read_positions, scan_cost
            from trit_table_words import table_cost
            require(read_positions(data) == h and scan_cost(h) == scan
                    and table_cost(2 if wide else 1) == table,
                    "kernel prices")
        costs[name] = Counter(rows=c.m, groups=n, terms=t, left=len(data), build=table,
                              slots=512 if wide else 256,
                              scan=scan, total=scan+table, reset=sum(s == 0 for _, s, _ in h),
                              flip=sum(s < 0 for _, s, _ in h))
    require(costs["step4"]["terms"] <= costs["step2"]["terms"] <=
            min(costs["straight"]["terms"], 2*costs["step4"]["terms"]), "step bounds")
    require(costs["path2"]["groups"] == costs["path4"]["groups"], "panel grouping")
    if diagnostics:
        # Transitive closure includes all six published methods.
        for cap in ("2", "4"):
            for dst, src in (("join", "path"), ("fold", "join"), ("fwd", "join"),
                             ("turn", "fwd"), ("flat", "fwd"), ("flat", "fold"),
                             ("mix", "flat"), ("mix", "turn"), ("fwd", "step"),
                             ("step", "straight"), ("flat", "unique")):
                src = src if src in ("straight", "unique") else src+cap
                require(all(costs[dst+cap][k] <= costs[src][k]
                            for k in ("groups", "terms", "scan", "left")), dst+" vs "+src)
        for v in ("fwd", "flat", "turn", "mix"):
            require(costs[v+"4"]["terms"] <= costs[v+"2"]["terms"]
                    <= 2*costs[v+"4"]["terms"], "common orders")
    return streams, costs


def controls(c):
    """Independent counts for the four other readers. No compiler or timing."""
    from trit_raw_words import scan_cost as raw
    from trit_split_words import scan_cost as split
    from trit_table_words import table_cost
    from trit_half_words import scan_cost as half
    bits = bitrows(c)
    counts = [(n.bit_count(), p.bit_count()) for p, n in bits]
    m = c.m
    widths = [(u+v, False) for u, v in counts]
    nnz = sum(t for t, _ in widths)
    zero = widths.count((0, False))
    results = {}

    def record(name, slots, terms, left, build, scan, formula, refs=0):
        require(scan == formula, "scan "+name)
        results[name] = Counter(rows=m, groups=m, terms=terms, left=left, build=build,
                                scan=scan, total=scan+build, refs=refs, slots=slots)

    record("raw", 0, nnz, 2*m+nnz, 0, raw(counts), 4+17*m+4*nnz)
    record("split", 128, nnz, 2*m+2*nnz, table_cost(0), split(counts), 4+15*m+4*nnz)
    for name, mode in (("half", 1), ("wide", 2)):
        record(name, 128 << mode, nnz, m+2*nnz, table_cost(mode),
               half(widths), 4+11*m+4*nnz-zero)
    # Charge 5 per reference. Reuse is beneficial only after saving >=2 terms.
    # For width 128 this also implies feasibility under the t<=126 ref header.
    hist = {name: [] for name in ("ref-zero", "prev", "ref2", "ref4")}
    for i, (p, n) in enumerate(bits):
        t = (p | n).bit_count()
        one = l1 = hamming = t
        for j in range(i-1, max(i-257, -1), -1):
            a, b = bits[j]
            x, y = p ^ a, n ^ b
            l = x.bit_count() + y.bit_count()
            h = (x | y).bit_count()
            if j == i-1:
                one = l
            l1, hamming = min(l, l1), min(h, hamming)
            if not l:
                break
        for name, cost in zip(hist, (t, one, l1, hamming), strict=True):
            hist[name].append((cost, True) if cost+2 <= t else (t, False))
    for name, rows in hist.items():
        terms, refs = sum(t for t, _ in rows), sum(active for _, active in rows)
        mode = 2 if name == "ref4" else 1
        record(name, 128 << mode, terms, m+2*terms+refs, table_cost(mode),
               half(rows, True), 4+13*m+4*terms+5*refs, refs=refs)
    return results


def compare_csv(c, plans, streams, costs):
    """Compare host materials without invoking the harness or rewriting files."""
    for name, v in costs.items():
        if name in PROBES:
            continue
        row = plans[c.name, name]
        refs = v["groups"]-v["reset"] if name in METHODS else v["refs"]
        fields = dict(groups=v["groups"], terms=v["terms"], refs=refs, reverse=v["flip"],
                      left_B=v["left"], work_B=8*v["slots"])
        for key, value in fields.items():
            require(int(row[key]) == value, f"{c.name} {name} {key}")
        if name in METHODS:
            data = streams[name]
            require(sha256(data).hexdigest() == row["left_sha"] and
                    sha256(data[2:2+2*c.m]).hexdigest() == row["plan_sha"], "frozen bytes")


def fixtures(diagnostics, prices, detail, compare=False):
    if compare:
        with (ROOT/"plans.csv").open(newline="") as src:
            plans = {(r["case"], r["method"]):r for r in DictReader(src)}
    totals, wins = defaultdict(Counter), defaultdict(Counter)
    digests = defaultdict(sha256)
    for c in cases():
        streams, costs = inspect(c, diagnostics, prices)
        if prices:
            costs.update(controls(c))
        if compare:
            compare_csv(c, plans, streams, costs)
        for name, data in streams.items():
            digests[name].update(c.name.encode()+b"\0"+pack("<I",len(data))+data)
        for name, count in costs.items():
            for band in ("all", c.band):
                totals[band, name].update(count)
            if detail:
                print("case", c.name, name, *(count[f] for f in FIELDS))
        for name in costs:
            for peer in costs:
                for key in ("terms", "left", "total"):
                    delta = costs[peer][key] - costs[name][key]
                    wins[name, peer, key]["better" if delta>0 else "worse" if delta<0
                                          else "same"] += 1
    require(totals["all","straight"]["rows"] == 34738, "pilot rows")
    print("band method", *FIELDS)
    for (band, name), count in totals.items():
        if detail or band in ("all", "difference"):
            print(band, name, *(count[f] for f in FIELDS))
    if detail:
        for name, digest in digests.items():
            print("sha256", name, digest.hexdigest())
    for name, peer, field in wins:
        if name != peer and field == "total" and (peer in ("half", "ref2", "ref4")
                                 or (name in PROBES and peer == "path"+name[-1])
                                 or (name in ("turn2", "turn4") and peer == "fwd"+name[-1])
                                 or (name in ("mix2", "mix4") and peer[:-1] in ("turn", "flat")
                                     and peer[-1] == name[-1])):
            print("cmp", name, peer, *(wins[name,peer,field][outcome]
                                     for outcome in ("better", "same", "worse")))


FIELDS = ("rows", "groups", "terms", "left", "build", "scan", "total", "reset", "flip", "refs")


def _brute_panels(c, streams):
    """Independent direct enumeration of the finite menu, for a few panels."""
    paths = {}
    for name in ("straight", "path2", "path4"):
        path = paths[name] = []
        decode(c, name, streams[name], trace=path)
    for global_merge in (False, True):
        pools = [set() for _ in range((c.m+255)//256)]
        for path in paths.values():
            orders = [[] for _ in pools]
            used = set()
            for dest in path:
                i = dest[0]
                key = ((0 if global_merge else i//256), c.rows[i])
                if key not in used:
                    orders[i//256].append(i)
                    used.add(key)
            for pool, order in zip(pools, orders, strict=True):
                pool.add(tuple(order))
        for reverse in (False, True):
            if reverse:
                for pool in pools:
                    pool.update([order[::-1] for order in pool])
            variant = (("fwd", "turn"), ("flat", "mix"))[global_merge][reverse]
            for wide in (False, True):
                best = None
                for ordering in product(*pools):
                    row = (0,)*128
                    cost = 0
                    for block in ordering:
                        for i in block:
                            nxt = c.rows[i]
                            cost += min(sum((s*x != y) if wide else abs(s*x-y)
                                            for x,y in zip(row,nxt,strict=True))
                                        for s in (0,1,-1))
                            row = nxt
                    best = min(cost, best) if best is not None else cost
                name = variant + ("4" if wide else "2")
                got = decode(c, name, streams[name])
                require(sum(t for t, _, _ in got) == best, "brute panel "+name)


def check():
    def pad(*r):
        return tuple(r) + (0,)*(128-len(r))

    zero = make("zero", "boundary", [pad()], 2)
    for name, data in routes(zero).items():
        require(len(data) == 5 and decode(zero, name, data) == [(0,0,1)], "minimum stream")
    tiny = make("three", "boundary", [pad(1,1),pad(1,0,1),pad(1,-1,1,1)], 5)
    _, costs = inspect(tiny, True)
    require([costs[k]["terms"] for k in ("path2","path4","fwd4")] == [6,7,6],
            "greedy reversal")
    full = (1,)*128
    end = (1,)*127 + (-1,)
    inv = tuple(-x for x in end)
    edge = make("edge", "boundary", [full, end, inv, inv, full, pad()], 3)
    streams = routes(edge)
    signed = decode(edge, "step2", streams["step2"])
    wide = decode(edge, "step4", streams["step4"])
    require(signed[:4] == [(128,0,1), (2,1,1), (0,-1,1), (0,1,1)] and
            wide[:4] == [(128,0,1), (1,1,1), (0,-1,1), (0,1,1)], "wide flips")
    require(pack("<H",4088) in streams["step4"], "wide largest offset")
    huge = make("end", "boundary", [pad()]*4096, 4)
    raw = routes(huge)
    require(decode(huge, "unique", raw["unique"]) == [(0,0,4096)], "last position")
    require(len(decode(huge, "path2", raw["path2"])) == 16, "local copies")
    a,b,c = tiny.rows
    example = make("blocks", "boundary",
                   [a,b,c,full]*64 + [a,inv,end,c]*64 + [c,inv,a,b], 8)
    packets, _ = inspect(example, True)
    for name, data in probes(example).items():
        require(packets[name] == data, "public probe stream")
    _brute_panels(example, packets)

    x = make("mutate", "boundary", [pad(1),pad(1)], 6)
    payload = routes(x)["unique"]
    require(payload == bytes((1,0,0,160,1,0,0,0,127)), "known payload")
    mutations = [payload[:i] for i in range(len(payload))]
    for j, flag in ((0,1), (3,32), (3,64), (3,128), (4,1), (5,32),
                    (5,16), (5,128), (6,1), (6,8), (7,8), (8,128)):
        bad = bytearray(payload)
        bad[j] ^= flag
        mutations.append(bytes(bad))
    for data in mutations:
        try:
            decode(x, "unique", data)
        except ValueError:
            continue
        raise ValueError("accepted mutation "+data.hex())

    cube = make("cube", "boundary", [pad(*r) for r in product((-1,0,1), repeat=3)], 1)
    words = bitrows(cube)
    for wide in (False, True):
        for left, v, right in product(words, repeat=3):
            require(transition(left,right,wide)[0] <= transition(left,v,wide)[0]
                    + transition(v,right,wide)[0], "triangle")
    print("ok: 39,366 shortcut checks, max width and position,",
          len(mutations), "mutations, 3-block enumeration")


if __name__ == "__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--check", action="store_true", help="small and boundary tests")
    cli.add_argument("--fixtures", action="store_true", help="replay all 26 pilot inputs")
    cli.add_argument("--probes", action="store_true", help="include twelve separate diagnostics")
    cli.add_argument("--prices", action="store_true", help="check other readers and tables")
    cli.add_argument("--detail", action="store_true", help="print per-input counts and hashes")
    cli.add_argument("--plans", action="store_true", help="compare prepared plans.csv")
    args = cli.parse_args()
    if args.check:
        check()
    if args.fixtures or args.probes or args.prices or args.detail or args.plans:
        fixtures(args.probes, args.prices, args.detail, args.plans)
    elif not args.check:
        cli.print_help()
