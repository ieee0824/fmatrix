"""Check ternary row/column compositions on the 26 development matrices only."""
from argparse import ArgumentParser
from collections import Counter, defaultdict
from functools import lru_cache
from struct import pack, unpack_from

from trit_pilot import cases, require
from trit_review import best, packet, plan
from trit_basis import grow, members, original, reuse_slots
from trit_routes import METHODS, PROBES, _schedule, bitrows, controls, decode, probes, routes, transition


@lru_cache(maxsize=2)
def path(c, name="mix2"):
    """Return immutable (zero-based destination tuple, mode) steps in R14 order."""
    require(name in METHODS + PROBES, "path name")
    if name in METHODS:
        data = routes(c)[name]
    else:
        kind, cap = name[:-1], name[-1]
        merge = kind in ("fold", "flat", "mix")
        bits = bitrows(c)
        owner, buckets = {}, defaultdict(list)
        for i, row in enumerate(bits):
            key = (0 if merge else i//256, row)
            buckets[owner.setdefault(key, i)].append(i)
        blocks = [defaultdict(list) for _ in range((c.m+255)//256)]
        for i in buckets:
            blocks[i//256]["straight"].append(i)
        for doubled, method in ((False, "path2"), (True, "path4")):
            for dest, _ in plan(c, doubled):
                i = dest[0]
                if i in buckets:
                    blocks[i//256][method].append(i)
        data = _schedule(c, bits, buckets, blocks, kind, cap)
    dests = []
    stats = decode(c, name, data, trace=dests)
    return tuple((dest, mode) for dest, (_, mode, _) in zip(dests, stats, strict=True))


EMPTY = (0, 0)


def labels(c, state):
    """Reconstruct the signed DAG from the R13 choices, including overwritten slots.

    Independently derive the physical recipe, a pair of disjoint ternary masks
    for each final symbol and an exact, non-wrapping value for the four lanes.
    """
    slots = [(1 << j, 0) for j in range(128)]
    values = [tuple(row) for row in c.b]
    program = []
    for cmd in state.program:
        u, v = cmd[:2]
        x, y = sorted((u, v))
        z = cmd[2] if len(cmd) == 3 else len(slots)
        sub = u > v
        require(x < y < len(slots) and 0 <= z <= len(slots) < 513, "sources")
        a, b = slots[x]
        p, n = slots[y]
        if sub:
            p, n = n, p
        require(not (a | b) & (p | n), "overlapping add")
        term = (a | p, b | n)
        value = tuple(i+(-j if sub else j)
                      for i, j in zip(values[x], values[y], strict=True))
        require(all(abs(v) <= 16384 for v in value), "table lane")
        if z == len(slots):
            slots.append(term)
            values.append(value)
        else:
            slots[z], values[z] = term, value
        program.append((x, y, z, sub))
    require(len(slots) == len(state.columns), "slot count")
    rows = [[0, 0] for _ in range(c.m)]
    for j, col in enumerate(state.columns):
        for code in members(col):
            neg, i = divmod(code, c.m)
            rows[i][neg] |= 1 << j
    rows = list(map(tuple, rows))
    for (positive, negative), literal in zip(rows, bitrows(c), strict=True):
        p = n = 0
        for mask, reverse in ((positive, False), (negative, True)):
            for j in members(mask):
                x, y = slots[j]
                require(not (p | n) & (x | y), "non-partition")
                p |= y if reverse else x
                n |= x if reverse else y
        require((p, n) == literal, "coefficients")
    return rows, values, program


def instruction(cmd, dual):
    """32-bit command, physical indexes including the dual orientation."""
    x, y, z, sub = cmd
    if dual:
        x, y, z, sub = 2*x, 2*y+sub, 2*z, False
    require(0 <= max(x, y, z) < 512, "physical slots")
    return x | y << 9 | int(sub) << 19 | z << 23


def rank_order(nodes, codes):
    """Exact greedy by same-signed overlap, updating all unvisited scores at once."""
    ordered = sorted(nodes, key=lambda i:((codes[i][0] | codes[i][1]).bit_count(), i))
    # A signed token occurs at most once in any one row. Use the high
    # half at +512 for the negative polarity, leaving 16 bits per candidate.
    powers = defaultdict(int)
    weights = []
    for j, i in enumerate(ordered):
        p, n = codes[i]
        token_set = p | n << 512
        weights.append(token_set.bit_count())
        for k in members(token_set):
            powers[k] |= 1 << (16*j)
    remain = ((1 << (16*len(ordered))) - 1)//65535
    choices = remain
    result = []
    while remain:
        k = ((choices & -choices).bit_length()-1)//16
        remain ^= 1 << (16*k)
        result.append(ordered[k])
        if not remain:
            break
        p, n = codes[ordered[k]]
        a, ai = best(sum(powers[t] for t in members(p | n << 512)) << 1, remain)
        b, bi = best(sum(powers[t] for t in members(n | p << 512)) << 1, remain)
        choices = remain if max(a, b) <= weights[k] else ai if a >= b else bi
    return tuple(result)


def orders(c, codes):
    """Same first destinations for input order, pilot mix2 and coded routing."""
    raw = path(c)
    owner = {dest[0]:dest for dest, _ in raw}
    blocks = [[] for _ in range((c.m+255)//256)]
    for i in owner:
        blocks[i//256].append(i)
    pools = []
    for block in blocks:
        if not block:
            continue
        ordered = (tuple(block), tuple(sorted(block)), rank_order(block, codes))
        pool = dict.fromkeys(ordered + tuple(v[::-1] for v in ordered))
        pools.append(tuple(pool))
    # A state need only retain the preceding row, independent of the mode
    # used when it was evaluated. Earlier panels may contain no new row.
    past = [(0, EMPTY)]
    layers = []
    for pool in pools:
        layer, scores = [], []
        for order in pool:
            first = codes[order[0]]
            score, origin = min((val + transition(prev, first, False)[0], j)
                                for j, (val, prev) in enumerate(past))
            score += sum(transition(codes[i], codes[j], False)[0]
                         for i, j in zip(order, order[1:]))
            scores.append((score, codes[order[-1]]))
            layer.append((origin, order))
        past = scores
        layers.append(layer)
    target, index = min((v, j) for j, (v, _) in enumerate(past))
    sequence = []
    for layer in reversed(layers):
        index, block = layer[index]
        sequence.append(block)
    best_order = [i for block in reversed(sequence) for i in block]

    def tuned(order):
        last = EMPTY
        result = []
        for i in order:
            cur = codes[i]
            result.append((owner[i], transition(last, cur, False)[1]))
            last = cur
        return tuple(result)

    return dict(plain=tuple(((i,), 0) for i in range(c.m)),
                unique=tuple((owner[i], 0) for i in sorted(owner)),
                fixed=tuned(owner), reroute=tuned(best_order)), target


def event(codes, order):
    """The two positive masks and two negative masks allow a repeated ID."""
    prev = EMPTY
    for dest, mode in order:
        y, n = codes[dest[0]]
        a, b = prev if mode == 1 else prev[::-1] if mode == -1 else EMPTY
        p1, p2 = y & ~a, b & ~n
        n1, n2 = n & ~b, a & ~y
        p = p1.bit_count() + p2.bit_count()
        q = n1.bit_count() + n2.bit_count()
        require(p+q <= (y | n).bit_count() <= 128, "reset bound")
        # Strict gain implies a common unmodified token. Every other raw
        # coordinate has at most one old and one new event, hence L1<=255.
        require(not mode or (y & a) | (n & b), "missing anchor")
        yield (p, q, mode, len(dest)), dest, (p1, p2, n1, n2)
        prev = y, n


def reduce_events(events, program, slots):
    """Identical local rewrite as the earlier-output competitor, for a register path."""
    from trit_joint_sparse import normalize
    rows = tuple((mode, a | b, x | y, (a & b) | (x & y))
                 for (_, _, mode, _), _, (a, b, x, y) in events)
    cooked = normalize(rows, program, slots)
    for (mode, p, n, two), (old, dest, _) in zip(cooked, events, strict=True):
        positive = p.bit_count() + (p & two).bit_count()
        negative = n.bit_count() + (n & two).bit_count()
        require(mode == old[2] and positive+negative <= old[0]+old[1], "rewrite")
        yield ((positive, negative, mode, len(dest)), dest, (p, p & two, n, n & two))


def audit_price(r, source, dual, rows, slots):
    """Independent arithmetic for the joint prices, including zero-command cases."""
    d = r["commands"]
    m = sum(count for _, _, _, count in rows)
    t = sum(p+n for p, n, _, _ in rows)
    g = len(rows)
    h = sum(mode != 0 for _, _, mode, _ in rows)
    if source == "route":
        ctl = 7 + 5*m + (17-3*dual)*g
        bytes_ctl = 2+2*m
    elif source == "plain":
        empty = sum(p+n == 0 for p, n, _, _ in rows)
        ctl = 4 + (15-4*dual)*m - dual*empty
        bytes_ctl = 0
    else:
        ctl = 5 + (17-3*dual)*m + 8*h
        bytes_ctl = 2*h
    right = (315,616)[dual] + 11*d + 2*((d+7)//8) + bool(d)*(10+dual)
    require(r["right"] == right and r["scan"] == ctl+4*t and
            r["left"] == 4*d + 2*t + bytes_ctl + (2-dual)*g and
            r["total"] == right + ctl+4*t and r["terms"] == t and
            r["table"] == slots*(8 << dual), "A32 price")


def pack_left(events, program, route, dual):
    """The prototype follows the common layouts. No per-input hidden signs."""
    head = bytearray()
    tags = bytearray()
    offsets = bytearray()
    for cmd in program:
        head.extend(pack("<I", instruction(cmd, dual)))
    if route:
        head.extend(pack("<H", len(events)))
    for (p, n, mode, _), dest, masks in events:
        if route:
            for j, i in enumerate(dest):
                flags = {0:2, 1:0, -1:1}[mode] if j == 0 else 0
                head.extend(pack("<H", i | (j+1 < len(dest)) << 13 | flags << 14))
        if dual:
            tags.append(128-p-n)
        else:
            tags.extend((128-p, 128-n))
        for j, mask in enumerate(masks):
            offset = 8*(j//2) if dual else 0
            scale = 16 if dual else 8
            for k in members(mask):
                offsets.extend(pack("<H", scale*k+offset))
    if route:
        offsets[::2], offsets[1::2] = offsets[1::2], offsets[::2]
        offsets.reverse()
    return bytes(head+offsets+tags[::-1])


def verify_left(c, data, commands, peak, route, dual):
    """Replay an actual byte stream using Python signed integers for all four lanes."""
    table = []
    for vec in c.b:
        table.append(vec)
        if dual:
            table.append(tuple(-x for x in vec))
    for at in range(0, 4*commands, 4):
        word, = unpack_from("<I", data, at)
        x, y, z, sub = word & 511, (word >> 9) & 511, word >> 23, (word >> 19) & 1
        require(not word & 0x740000 and z <= len(table) and max(x,y)<len(table),
                "program word")
        vx, vy = table[x], table[y]
        val = tuple(i-j if sub else i+j for i,j in zip(vx,vy,strict=True))
        require(all(abs(v) <= 16384 for v in val), "builder overflow")
        if dual:
            require(not (sub or x%2 or z%2), "dual alignment")
        table[z:z+1+dual] = [val, tuple(-v for v in val)] if dual else [val]
    require(len(table) == peak*(1+dual), "peak")
    low, high = 4*commands, len(data)
    groups = c.m
    end = low
    if route:
        groups, = unpack_from("<H", data, low)
        low += 2
        end = low+2*c.m
    cursor = high-(2-dual)*groups if route else low
    seen = bytearray(c.m)
    acc = [0]*4
    for i in range(groups):
        flags = data[low+1] >> 6 if route else 2
        require(flags != 3 and (i or flags == 2), "first row")
        if flags:
            acc = [0]*4 if flags == 2 else [-v for v in acc]
        for sign in ((1,) if dual else (1,-1)):
            high -= 1
            t = 128-data[high]
            require(0 <= t <= 128, "jump")
            for _ in range(t):
                if route:
                    cursor -= 2
                off, = unpack_from("<H", data, cursor)
                if not route:
                    cursor += 2
                require(off % 8 == 0 and off//8 < len(table), "offset")
                vec = table[off//8]
                for j in range(4):
                    acc[j] += sign*vec[j]
                    require(-32640 <= acc[j] <= 32640, "lane overflow")
        while True:
            if route:
                word, = unpack_from("<H", data, low)
                low += 2
            else:
                word = i
            pos = word & 8191
            require(pos < c.m and not seen[pos] and tuple(acc) == c.expected[pos], "result")
            seen[pos] = 1
            if not word & 8192:
                break
    require(all(seen) and (cursor == low == end if route else cursor == high), "cursors")


def own(c, verify=True):
    """Dictionary first, from direct rows. Then choose modes/order on its final slots."""
    from trit_joint_pipe import price
    beg = original(c)
    trained, = grow(beg, (1024,), live_limit=512)
    result = {}
    for cap in (256,512):
        state = reuse_slots(beg, trained, cap)
        codes, table, program = labels(c, state)
        peak = len(table)
        menu, bound = orders(c, codes)
        for name, order in menu.items():
            selected = list(event(codes, order))
            variants = [(name, selected)]
            if name in ("fixed", "reroute"):
                variants.append((name+"med", list(reduce_events(selected, program, peak))))
            for tag, events in variants:
                rows = [row for row, _, _ in events]
                source = "plain" if name == "plain" else "route"
                for dual in ((False, True) if cap == 256 else (False,)):
                    key = tag + ("D" if dual else str(cap//128))
                    v = price(rows, len(program), source=source, dual=dual, slots=peak)
                    v.update(groups=len(rows), refs=sum(m != 0 for _, _, m, _ in rows))
                    audit_price(v, source, dual, rows, peak)
                    if verify and tag in ("plain", "reroutemed"):
                        wire = pack_left(events, program, source == "route", dual)
                        require(len(wire) == v["left"], "wire bytes")
                        verify_left(c, wire, len(program), peak, source=="route", dual)
                    result[key] = v
        suffix = str(cap//128)
        require(result["reroute"+suffix]["terms"] == bound <=
                result["fixed"+suffix]["terms"] <= result["unique"+suffix]["terms"],
                "monotone token objective")
    return result


def unique_control(c):
    """Train on one representative per distinct row. Every mode is reset."""
    from trit_joint_basis import discover, prefix, prepare, residual, run_plan
    steps = tuple((dest, 0) for dest, _ in path(c))
    reps = residual(c, steps)
    target = prepare(c)
    trace = discover(reps, False)
    return {name:run_plan(c, target, reps, prefix(trace, limit, dual), compact=False,
                          route=True, dual=dual)
            for name, limit, dual in (("once2", 256, False), ("once4", 512, False),
                                      ("onceD", 256, True))}


KEYS = ("terms", "commands", "left", "table", "right", "scan", "total")


def pilot(c):
    """Use all six original and twelve diagnostic route prices, including wide."""
    from trit_route_words import read_positions, scan_cost
    from trit_table_words import table_cost
    results = {}
    for name, spec in controls(c).items():
        results[name] = dict(spec, table=spec["slots"]*8, commands=0, right=spec["build"])
    data = routes(c) | probes(c)
    require(data["mix2"] == packet(c, path(c), "signed", True)[0], "same R14 stream")
    for name, payload in data.items():
        hist = read_positions(payload)
        g = len(hist)
        t = sum(count for count, _, _ in hist)
        wide = name.endswith("4")
        scan = scan_cost(hist)
        right = table_cost(1+wide)
        require(scan == 7+5*c.m+14*g+4*t and len(payload) == 2+2*c.m+g+2*t, "R14")
        results[name] = dict(terms=t, commands=0, groups=g, left=len(payload),
                             table=2048 << wide, right=right, scan=scan, total=scan+right)
    return results


def equal(values, *names):
    for field in KEYS:
        require(len({values[name][field] for name in names}) == 1,
                f"mismatch: {names}, {field}")


def combined(c, verify=True, include_theory=True):
    from trit_joint_basis import compare as basis
    from trit_joint_codec import compare as codec
    from trit_joint_sparse import compare as sparse
    from trit_joint_pipe import compare as pipe
    all_prices = {}

    def merge(prefix, values):
        for name, row in values.items():
            require(all(type(row[k]) is int and row[k] >= 0 for k in KEYS), "price fields")
            require(row["table"] <= 4096 and row["total"] == row["right"]+row["scan"],
                    "price fields")
            all_prices[prefix+"."+name] = row

    merge("R14", pilot(c))
    merge("prior", own(c, verify))
    merge("prior", unique_control(c))
    merge("basis", basis(c))
    merge("lut", codec(c))
    merge("back", sparse(c, verify=verify))
    merge("pipe", pipe(c))
    if include_theory:
        from trit_joint_theory import compare as theory
        merge("theory", theory(c, verify=verify))
    equal(all_prices, "R14.half", "back.signed")
    equal(all_prices, "R14.split", "back.single", "lut.direct")
    equal(all_prices, "R14.mix2", "basis.mix", "lut.rowdual")
    equal(all_prices, "basis.mixsplit", "lut.row")
    equal(all_prices, "prior.plain2", "back.dict2")
    equal(all_prices, "prior.plain4", "back.dict4")
    equal(all_prices, "prior.plainD", "back.dual4")
    for name, v in all_prices.items():
        audit_kernel(c, name, v)
    return all_prices


def family(name):
    """Single sides and the stronger exact-duplicate-only comparison."""
    tag, key = name.split(".")
    if tag == "R14":
        return "row"
    if tag == "prior":
        if key.startswith("plain"):
            return "column"
        if key.startswith(("once", "unique")):
            return "copy"
    if tag == "basis":
        if key.startswith(("plain", "pdual")):
            return "column"
        if key in ("mix", "mixsplit"):
            return "row"
    if tag == "lut":
        if key.startswith("lut"):
            return "column"
        if key in ("direct", "row", "rowdual", "share"):
            return "row"
    if tag == "back":
        if key.startswith("dict") or key == "dual4":
            return "column"
        if key in ("single", "signed", "signedback", "back"):
            return "row"
    return "joint"


def kernel(name):
    """Classify which new reader is needed in addition to the R14 readers."""
    tag, key = name.split(".")
    if tag == "R14":
        return "previous"
    if tag == "pipe":
        return "late"
    if tag == "back":
        return "table" if key in ("single","signed","dict2","dict4","dual4") else "ref"
    if family(name) == "column" or name == "lut.direct":
        return "table"
    direct = (tag == "basis" and (key == "mix" or key.startswith("dual"))
              or tag == "prior" and key.endswith("D")
              or tag == "lut" and key.endswith("dual")
              or tag == "theory" and key.endswith("4"))
    return "table" if direct else "route"


def audit_kernel(c, name, v):
    """Calculate the fields from aggregate counts, independent of each encoder."""
    tag, key = name.split(".")
    kind = kernel(name)
    if kind == "previous":
        return
    nominal = family(name) == "column" or name in ("back.single","back.signed","lut.direct")
    g = c.m if nominal or kind == "ref" else len(path(c))
    d, t, m = v["commands"], v["terms"], c.m
    dual = (tag == "basis" and (key.startswith(("dual", "pdual")) or key == "mix")
            or tag == "lut" and key.endswith("dual")
            or tag == "prior" and key.endswith("D")
            or tag == "back" and key.startswith(("dual", "signed"))
            or tag == "theory" and key.endswith("4"))
    right = 315 + dual*301 + bool(d)*(10+dual) + 11*d + 2*((d+7)//8)
    left = 4*d + 2*t
    if kind == "late":
        s = v["negations"]
        right += bool(s)*8 + 6*s + 2*((s+7)//8)
        left += 2 + 4*s
        dual = True
    if kind == "ref":
        h = v["refs"]
        base = 5+(17-3*dual)*m+8*h
        left += 2*h
    elif nominal:
        base = 4+15*m
        if dual:
            base -= 4*m + sum(not any(row) for row in c.rows)
    else:
        base = 7+5*m+(17-3*dual)*g
        left += 2+2*m
    require(right == v["right"] and v["scan"] == base+4*t and
            left+(2-dual)*g == v["left"], "aggregate "+name)


def pick(values, cap, groups, deny=(), readers=None):
    keys = [k for k,v in values.items() if family(k) in groups and v["table"]<=cap
            and not k.startswith(deny) and (readers is None or kernel(k) in readers)]
    return min(keys, key=lambda k:(values[k]["total"], values[k]["left"], k))


def collectors(values, cap):
    single = ("row", "column")
    controls_only = single + ("copy",)
    all_types = controls_only + ("joint",)
    ready = ("previous", "table")
    return {
        "rows": pick(values, cap, ("row",)),
        "cols": pick(values, cap, ("column",)),
        "single": pick(values, cap, single),
        "copies": pick(values, cap, controls_only),
        "joint": pick(values, cap, ("joint",)),
        "all": pick(values, cap, all_types),
        "previous": pick(values, cap, all_types, readers=("previous",)),
        "table": pick(values, cap, all_types, readers=ready),
        "plusSplit": pick(values, cap, all_types, readers=ready+("route",)),
        "plusRef": pick(values, cap, all_types, readers=ready+("ref",)),
        "plusLate": pick(values, cap, all_types, readers=ready+("late",)),
        "withoutPrior": pick(values, cap, all_types, ("prior.",)),
        "withoutBasis": pick(values, cap, all_types, ("basis.",)),
        "withoutLut": pick(values, cap, all_types, ("lut.",)),
        "withoutBack": pick(values, cap, all_types, ("back.",)),
        "withoutPipe": pick(values, cap, all_types, ("pipe.",)),
    }


def accumulate(target, v):
    target.update({k:v[k] for k in KEYS if k != "table"})
    target["table"] = max(target["table"], v["table"])


def run(detail=False, verify=True, include_theory=True):
    totals, selections, wins = defaultdict(Counter), defaultdict(Counter), defaultdict(Counter)
    count = outputs = 0
    for c in cases():
        values = combined(c, verify, include_theory)
        count += 1
        outputs += 4*c.m
        for name,v in values.items():
            if detail:
                print("case", c.name, name, *(v[k] for k in KEYS))
            for band in ("all", c.band):
                accumulate(totals[band, name], v)
        for cap in (2048,4096):
            picked = collectors(values, cap)
            for group, name in picked.items():
                v = values[name]
                for band in ("all", c.band):
                    key = (band,cap,group)
                    accumulate(selections[key], v)
                    saved = v["total"]-values[picked["all"]]["total"]
                    wins[key].update(gap=saved, improved=saved>0)
                if detail:
                    print("choose", c.name, cap, group, name, *(v[k] for k in KEYS))
        print("checked", count, c.name, flush=True)
    require(count == 26 and outputs == 138952, "development roster")
    print("band method", *KEYS)
    for (band,name),st in sorted(totals.items()):
        if band == "all" or detail:
            print("stats", band, name, *(st[k] for k in KEYS))
    for (band,cap,group),st in sorted(selections.items()):
        if group in ("rows", "cols", "single", "copies", "joint", "all") or band == "all":
            s = wins[band,cap,group]
            print("price", band, cap, group, *(st[k] for k in KEYS), s["improved"], s["gap"])


def checks():
    """Algebraic edge checks, independent of the 26-input empirical comparison."""
    from trit_joint_pipe import price

    # Prefix dictionary e_1, ..., e_k, e_1+e_2, ..., sum_i e_i.
    # The greedy decomposition of the isolated suffix has no first pair.
    for k in range(4, 129):
        y, z = (1 << k)-1, (1 << k)-2

        def cover(mask):
            size = 0
            for j in range(1, k+1):
                if mask & ((1 << j)-1) != (1 << j)-1:
                    break
                size = j
            return mask.bit_count()-size+int(size>0)

        def row_cost(a, b):
            # A polarity flip adds only more nonnegative coefficients here.
            # Only test 0 and +previous. Signed cancellation precedes greedy.
            return min(cover(b), cover(b & ~a)+cover(a & ~b))

        cost = row_cost(0,y) + row_cost(y,0) + row_cost(0,y) + row_cost(y,z)
        short = row_cost(0,y) + row_cost(y,0) + row_cost(0,z)
        require((cost, short) == (3,k), "shortcut counterexample")
        # In *token* coordinates computed once per row, the shortcut holds.
        py, pz = (1 << (2*k-2), 0), (z, 0)
        require(transition(EMPTY, pz, False)[0] <=
                transition(EMPTY, py, False)[0] + transition(py, pz, False)[0],
                "fixed token shortcut")

    tested = 0
    for dual in (False, True):
        slots = 256 if dual else 512
        for method in ("route","plain","ref"):
            for d in (0,1,7,8,9,255,256,384,640):
                for width in (0,1,2,126,127,128):
                    rows = [(0,0,0,1), (width//2, width-width//2,
                            int(method != "plain"), 2 if method == "route" else 1)]
                    sample = price(rows,d,source=method,dual=dual,slots=slots)
                    audit_price(sample, method, dual, rows, slots)
                    tested += 1
    print("ok:", tested, "prices; 125 prefix-dictionary counterexamples")


if __name__ == "__main__":
    args = ArgumentParser(description=__doc__)
    args.add_argument("--check", action="store_true", help="structural and price checks")
    args.add_argument("--fixtures", action="store_true", help="26 development cases only")
    args.add_argument("--detail", action="store_true", help="include case and band details")
    flags = args.parse_args()
    if flags.check:
        checks()
    if flags.fixtures or flags.detail:
        # Share path() caches with the other modules that import this file.
        from trit_joint_review import run as shared_run
        shared_run(flags.detail)
    elif not flags.check:
        args.print_help()
