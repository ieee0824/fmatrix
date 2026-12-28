"""Independent compact host packets for four early-output schedules.

This file writes no data. The bench driver imports packets(c); --fixtures
also replays the stream, checks both final layouts and reports their sizes.
"""
from argparse import ArgumentParser
from collections import Counter, defaultdict
from hashlib import sha256
from itertools import groupby
from struct import iter_unpack, pack, pack_into, unpack_from

import emit_drop
import emit_fixed
from emit_fixed import Case, Plan, require

METHODS = ("single", "fixed", "drop", "advance")


def groups(rows):
    """On each stage order by (width, destination), chunk at 256 rows."""
    ordered = sorted(rows, key=lambda row: (len(row[1]), row[0]))
    for t, same in groupby(ordered, key=lambda row: len(row[1])):
        chunk = list(same)
        for i in range(0, len(chunk), 256):
            yield t, chunk[i:i+256]


def encode(c: Case, p: Plan) -> bytes:
    """Pack only the schedule. The caller supplies the old recipe separately."""
    require(1 <= len(p.stages) <= min(c.m,257) and 1 <= c.m <= 16384, "shape")
    require(0 <= p.n <= 256 and (not p.n or c.d == 127), "program size")
    data = bytearray(pack("<H", len(p.stages)))
    start = terms = rows = ng = 0
    for si, stage in enumerate(p.stages):
        gs = list(groups(stage.rows))
        n = stage.stop - start
        require((0 if si == 0 else 1) <= n <= 254 and 1 <= len(gs) <= 255, "stage header")
        data.extend((n, len(gs)))
        ng += len(gs)
        for x, y, z in p.program[start:stage.stop]:
            require(1 <= x < y <= 128+c.d and 1 <= z <= 255, "program ID")
            data.extend((x, y, z))
        start = stage.stop
        for t, group in gs:
            require(0 <= t <= 128, "width")
            data.extend((t, len(group)-1))
            rows += len(group)
            terms += t*len(group)
            for pos, ids in group:
                require(0 <= pos < c.m, "position")
                data.extend(pack("<H", pos))
                data.extend(ids)
    require(start == len(p.program) == p.n and rows == c.m and terms == p.terms, "totals")
    require(len(data) == 2 + 2*len(p.stages) + 3*p.n + 2*ng + 2*rows + terms, "size")
    return bytes(data)


def packets(c: Case) -> dict[str, tuple[Plan, bytes]]:
    """Return (host plan, unpadded packet) in the specified order."""
    plans = (emit_fixed.solve(c, max_stages=1), emit_fixed.solve(c),
             emit_drop.plan(c), emit_drop.advanced(c))
    return {name: (p, encode(c, p)) for name, p in zip(METHODS, plans, strict=True)}


class Sides:
    """Append low data, prepend LE uint16s on the upper side."""

    def __init__(self, c, stages):
        self.low = bytearray(pack("<H", c.d))
        self.low.extend(c.origin.to_bytes(16, "little"))
        for x, y in c.base:
            self.low.extend((x-1, y-1))
        self.align()
        # At most one group and one position field per row.
        self.high = bytearray(2*(1+stages+2*c.m))
        self.end = len(self.high)
        self.push(stages)

    def push(self, v):
        self.end -= 2
        require(self.end >= 0, "too many fields")
        pack_into("<H", self.high, self.end, v)

    def align(self):
        self.low.extend(bytes(-len(self.low) % 4))

    def finish(self):
        self.low.extend(self.high[self.end:])
        return bytes(self.low)


def lanes(v):
    # Signed base 2**20 is injective here: even the largest difference
    # between candidate and reference components is less than 2**20.
    a, b, d, e = v
    return a + (b << 20) + (d << 40) + (e << 60)


def before(c):
    """Old row partitions and right-hand values before any overwrites."""
    labels = [0]*256
    values = [0]*256
    columns = [0]*256
    for j, row in enumerate(iter_unpack("<4b", c.right), 1):
        values[j] = lanes(row)
        columns[j] = 1 << (j-1)
        if c.origin & columns[j]:
            values[0] += values[j]
            values[j] = -values[j]
    for j, (x, y) in enumerate(c.base, 129):
        require(1 <= x < y < j and not columns[x] & columns[y], "base support")
        columns[j] = columns[x] | columns[y]
        values[j] = values[x] + values[y]
    for j in range(1, 129+c.d):
        labels[j] = 1 << j
    targets = []
    for old in c.old:
        cols = ids = 0
        for j in old:
            require(columns[j] and not cols & columns[j], "old partition")
            cols |= columns[j]
            ids |= labels[j]
        targets.append(ids)
    return tuple(targets), tuple(labels), tuple(values), tuple(columns)


OFFSETS = tuple(pack("<H", 8*v) for v in range(256))


def inspect(c, raw, source=None, eligibility=None):
    """Consume bytes alone, replay physical slots and construct layouts A/C.

    This host oracle additionally requires the saved old-ID partition. That
    is a benchmark invariant, stronger than just matching the input columns.
    """
    require(1 <= c.m <= 16384 and len(raw) >= 2, "shape or length")
    count = int.from_bytes(raw[:2], "little")
    require(1 <= count <= min(c.m,257), "stage count")
    targets, old, table, support = source or before(c)
    labels, values, cols = list(old), list(table), list(support)
    a, h = Sides(c, count), Sides(c, count)
    seen = bytearray(c.m)
    used_by = [0]*256
    refs = Counter()
    permitted = [None]
    selected = set()
    stats = Counter(packet=len(raw), stages=count, rows=c.m)
    at = 2
    for si in range(count):
        require(at+2 <= len(raw), "missing stage")
        n, ng = raw[at:at+2]
        at += 2
        end = at+3*n
        require((not si or n) and stats["commands"]+n <= 256 and
                n <= 254 and (not n or c.d == 127) and ng and end <= len(raw),
                "stage header or program")
        for out in (a, h):
            out.push(256*n+ng)
            out.low.extend(raw[at:end])
            out.align()
        for x, y, z in iter_unpack("BBB", raw[at:end]):
            require(1 <= x < y <= 255 and z and labels[x] == old[x]
                    and labels[y] == old[y], "command operand")
            require(not cols[x] & cols[y], "command overlap")
            if eligibility is not None:
                require((x, y) in eligibility and (x, y) not in selected, "not a global pair")
                selected.add((x, y))
                permitted.append(eligibility[x, y])
            stats["alias"] += z in (x, y)
            stats["reuse"] += bool(used_by[z])
            stats["commands"] += 1
            used_by[z] = stats["commands"]
            labels[z] = labels[x] | labels[y]
            values[z] = values[x] + values[y]
            cols[z] = cols[x] | cols[y]
        at = end
        last_t = -1
        last_N = 0
        for _ in range(ng):
            require(at+2 <= len(raw), "missing group")
            t, minus = raw[at:at+2]
            at += 2
            N = minus+1
            require(last_t <= t <= 128 and (t != last_t or last_N == 256),
                    "width order or short group")
            require(at+(t+2)*N <= len(raw), "row truncation")
            if t != last_t:
                last_pos = -1
            last_t, last_N = t, N
            a.push(256*(128-t)+minus)
            h.push(256*t+minus)
            stats["groups"] += 1
            stats["terms"] += t*N
            stats["full_groups"] += N == 256
            for _ in range(N):
                pos = raw[at] + 256*raw[at+1]
                ids = raw[at+2:at+t+2]
                at += 2+t
                require(last_pos < pos < c.m and not seen[pos], "row position")
                seen[pos] = 1
                last_pos = pos
                actual = values[0]
                mask = prev = 0
                for v in ids:
                    require(prev < v and labels[v] and not labels[v] & mask, "row ID")
                    mask |= labels[v]
                    prev = v
                    actual += values[v]
                    if used_by[v]:
                        refs[used_by[v]] += 1
                        if eligibility is not None:
                            ok = permitted[used_by[v]]
                            require(ok[pos//8] & (1 << (pos % 8)), "changed global pair use")
                    h.low.extend(OFFSETS[v])
                require(mask == targets[pos], "different old partition")
                require(actual == lanes(unpack_from("<4i", c.answer, 16*pos)), "answer")
                h.push(pos)
                if t in (1, 2):
                    a.low.extend(pack("<I", int.from_bytes(ids, "little") + (pos << 16)))
                else:
                    a.push(pos)
                    a.low.extend(bytes(-t % 4))
                    a.low.extend(ids)
        if si+1 < count:
            h.align()
    require(at == len(raw) and all(seen), "trailing data or missing destination")
    stats["min_uses"] = min((refs[j] for j in range(1, stats["commands"]+1)), default=0)
    return a.finish(), h.finish(), stats


# Cases and methods have an explicit order; the length scopes each binary.
HASHES = {
    "packet": "700a64482827064c69979d41b161df4717a4df09528e070ced231bc938393211",
    "A": "b7e2ea8f066ccb907285a31bbdbf43908946fe8ceb6b4deb374449547978de6d",
    "C": "b9fd4c097f61bfb21ed13f70460c3cd0c67796163d0f119dd04b09c5f345d83f",
}


def audit(c, p, data, source=None, eligibility=None):
    from emit_scan import wire, layout
    a, h, stats = inspect(c, data, source, eligibility)
    require(stats["commands"] == p.n and stats["terms"] == p.terms, "plan counts")
    for name, actual in (("A", a), ("C", h)):
        ref = wire(c, p, name)
        legacy, size = layout(c, p, name)
        require(len(actual) == size and actual == ref, name+" layout")
        # Remove legacy stage/realignment estimates before adding current
        # scanner entry costs. The table-update helper remains included.
        extra = len(p.stages) if name == "A" else 2-4*len(p.stages)
        stats["body_"+name] = legacy+extra
        stats[name] = len(actual)
    return a, h, stats


def assembly_counts(p, stats):
    from emit_four_words import scan_cost as four
    from emit_half_words import scan_cost as half
    from reclaim_table_words import table_cost
    prev = af = cf = 0
    for s in p.stages:
        hist = Counter(len(ids) for _, ids in s.rows)
        update = table_cost(s.stop-prev)
        prev = s.stop
        af += four(hist)+update
        cf += half(hist)+update
    require((af, cf) == (stats["body_A"], stats["body_C"]), "scanner costs")


def global_wire(c, include_usage=False):
    """One C stage, no commands, append all sums to the old dictionary."""
    from dataclasses import replace
    from emit_scan import wire
    remaining, hits = emit_fixed.assignment(c.masks, c.edges)
    base = c.base + c.edges
    full = replace(c, d=len(base), base=base)
    ids = [[] for _ in c.old]
    for j, mask in enumerate((*remaining, *hits)):
        for i in emit_fixed.members(mask):
            ids[i].append(j)
    stage = emit_fixed.Stage(0, tuple(enumerate(ids)))
    terms = sum(map(len, ids))
    plan = Plan(0, 0, 0, terms, (), (stage,))
    raw = wire(full, plan, "C")
    # Verify the table covers every selector including the last 511.
    require(max((r[-1] for r in ids if r), default=0) <= 128+len(base) <= 511, "global selector")
    hist = Counter(map(len, ids))
    require(terms == sum(map(len, c.old))-sum(x.bit_count() for x in hits), "global terms")
    require(all(v.bit_count() >= 11 for v in hits), "global minimum usage")
    require(max(len(r)-len(j) for r,j in zip(c.old,ids)) <= 128-max(hist), "width and extra depth")
    if not include_usage:
        return raw, hist
    eligible = {e: v.to_bytes((c.m+7)//8,"little") for e,v in zip(c.edges,hits,strict=True)}
    return raw, hist, eligible


def update_cost(n):
    """A lower bound for table updates across any stage partition."""
    return 0 if n == 0 else 13 + 35*(n//4) + (0,12,21,29)[n % 4]


def relaxed_gap(delta):
    """Uniform lower bound on the C body gap near the rejection threshold."""
    require(0 <= delta <= 1242, "certificate range")
    # At maximum global width 127 each row moves by at most one.
    # There are at most 95 losing widths and four extra losses.
    # Otherwise clamp both histograms at 126 and charge each loss run.
    d = max(99, (delta+78*126)//91)
    best = 10**9
    for N in range(1,257):
        n = max(0, N-delta//11)
        # In one stage all n results must coexist with all required old
        # singletons. With two or more stages the extra entry costs >=11.
        saved = max(min(d, (383-n)//2-1), d-1)
        best = min(best, 4*delta-11*saved+update_cost(n)-14*N)
    return best


def certified():
    require(all(update_cost(n) < update_cost(n+1) for n in range(256)), "monotone")
    require(all(update_cost(i+j) <= update_cost(i)+update_cost(j)
                for i in range(1,257) for j in range(1,257-i)), "subadditive")
    require(all(r*(r+1)//2 >= 13*r-78 for r in range(128)), "supporting line")
    require(4*1243 > 11*126+14*256, "large gaps")
    require(relaxed_gap(808) == 0 and relaxed_gap(809) == 4, "bound endpoints")
    require(min(map(relaxed_gap,range(809,1243))) > 0, "C certificate")
    print("C body gap lower bounds at delta=808,809:", relaxed_gap(808), relaxed_gap(809))


def headers(hist):
    return sum((11+(t == 0))*((n+255)//256) for t, n in hist.items())


def account(c, p, ref, stats):
    """Split the C body gap into stages, row widths and right-table work."""
    from reclaim_table_words import table_cost
    hist = Counter()
    update = split = prev = 0
    for stage in p.stages:
        counts = Counter(len(ids) for _, ids in stage.rows)
        hist.update(counts)
        split += headers(counts)
        update += table_cost(stage.stop-prev)
        prev = stage.stop
    require(hist[0] == ref[0], "zero residual rows")
    Tref = sum(t*n for t, n in ref.items())
    full = 11+headers(ref)+10*c.m-5*ref[0]+4*Tref+14*len(c.edges)
    stats["stage_tax"] = 11*(len(p.stages)-1)+split-headers(hist)
    stats["width_tax"] = headers(hist)-headers(ref)+4*(p.terms-Tref)
    stats["table_gap"] = update-14*len(c.edges)
    stats["global_C"] = full
    require(stats["stage_tax"] >= 0, "negative splitting penalty")
    require(stats["body_C"] == full+stats["stage_tax"]+stats["width_tax"]+stats["table_gap"],
            "C body identity")
    delta = p.terms-Tref
    N = len(c.edges)
    require(delta >= 11*(N-p.n), "omitted uses")
    saved = (headers(ref)-headers(hist))//11
    if N:
        require(max(ref) <= 127 and max(hist) <= 127, "positive extension bound")
        if max(ref) <= 126:
            require(91*saved <= delta+78*126, "run displacement")
        elif delta <= 1242:
            require(saved <= 99, "one-step displacement")
        if len(p.stages) == 1:
            require(2*max(ref)+p.n <= 383, "one-stage occupancy")
    difference = stats["body_C"]-full
    b = sum(t > 0 for t in ref)
    lower = 4*delta-11*min(delta, max(0,b-1))+update_cost(max(0, N-delta//11))-14*N
    require(lower <= difference, "three-number gap")
    stats["width_test"] = int(lower > 0)
    stats["excluded"] = int(delta >= 809)
    stats["larger"] = int(difference > 0)
    require(delta < 809 or difference > 0, "universal gap")
    require(stats["body_A"] > stats["body_C"] and stats["A"] <= stats["C"],
            "A/C tradeoff")


def saved_form(row, packet, raw, body):
    require(int(row["packet_B"]) == len(packet) and row["packet_sha"] == sha256(packet).hexdigest(),
            "saved packet")
    require(int(row["left_B"]) == len(raw) and row["left_sha"] == sha256(raw).hexdigest(),
            "saved left stream")
    require(int(row["bodies"]) == body, "saved body count")


def fixtures(verbose=False, compare=False, saved=False):
    if saved:
        rows = emit_fixed.records(emit_fixed.ROOT/"results/row-order/emit/plans.csv")
        index = {(r["case"], r["method"]): r for r in rows}
        require(len(index) == len(rows) == 42*9, "saved roster")
    sums = defaultdict(Counter)
    largest = defaultdict(tuple)
    maxima = Counter()
    digests = {k: sha256() for k in HASHES}
    global_digest = sha256()
    global_size = 0
    identical = Counter()
    for c in emit_fixed.cases():
        for d in digests.values():
            d.update(c.name.encode()+b"\0")
        prepared = before(c)
        total = 0
        full, ref, eligible = global_wire(c, include_usage=True)
        global_digest.update(c.name.encode()+b"\0"+pack("<I",len(full))+full)
        global_size += len(full)
        case_id = c.name.replace("pairs512-", "emit-", 1)
        plans = packets(c)
        if len({v for _, v in plans.values()}) == 1:
            identical[c.band] += 1
        for name, (p, data) in plans.items():
            a, h, stats = audit(c, p, data, prepared, eligible)
            if compare:
                assembly_counts(p, stats)
            account(c, p, ref, stats)
            if saved:
                if name == METHODS[0]:
                    saved_form(index.pop((case_id, "global")), b"", full,
                               stats["global_C"]-14*len(c.edges))
                for layout, raw in (("A", a), ("C", h)):
                    saved_form(index.pop((case_id, name+"-"+layout.lower())), data, raw,
                               stats["body_"+layout])
            require(not p.n or stats["min_uses"] >= 11, "low-use command")
            for key, raw in (("packet", data), ("A", a), ("C", h)):
                digests[key].update(pack("<I", len(raw)))
                digests[key].update(raw)
                largest[name, key] = max(largest[name, key], (len(raw), c.name))
            total += len(data)
            if verbose:
                print(c.name, name, dict(stats))
            for stage in p.stages:
                maxima["stage_groups"] = max(maxima["stage_groups"],
                                              sum(1 for _ in groups(stage.rows)))
            del stats["min_uses"]
            stats["cases"] = 1
            for key in (c.band, "all"):
                sums[key, name].update(stats)
        largest["all", "packet"] = max(largest["all", "packet"], (total, c.name))
    if saved:
        require(not index, "extra saved rows")
        print("verified 378 saved layouts, packets and scanner totals")
    for d, value in digests.items():
        require(HASHES[d] == value.hexdigest(), "digest "+d)
        print("sha256", d, value.hexdigest())
    require(global_digest.hexdigest() == "f61d31e6237a8e1253f2cba0d151e108da3fc9c8dc12de5bd8322ab667533964",
            "C global digest")
    print("global C", global_digest.hexdigest(), global_size)
    print("identical four packets", dict(identical))
    fields = ("cases", "rows", "terms", "commands", "stages", "groups", "full_groups",
              "alias", "reuse", "packet", "A", "C", "body_A", "body_C",
              "global_C", "stage_tax", "width_tax", "table_gap", "excluded", "width_test", "larger")
    print("band method", *fields)
    for (band, name), stats in sorted(sums.items()):
        print(band, name, *(stats[x] for x in fields))
    print("peak groups per stage", maxima["stage_groups"])
    for key, val in largest.items():
        print("largest", *key, *val)
    require(largest["all", "packet"][0] == 2202506, "packet reserve")
    require(all(sums["all", n]["cases"] == 42 for n in METHODS), "number of inputs")


def checks():
    from emit_fixed import Stage
    certified()

    def case(old, base=()):
        m = len(old)
        return Case("probe", "", m, len(base), old, (), (), base, 0, bytes(512), bytes(16*m))

    def reject(c, data):
        try:
            inspect(c, data)
        except ValueError:
            return
        raise AssertionError("invalid packet accepted")

    # Mutated positions or selectors are invisible to a numerical test with
    # a zero right operand. Validation must compare the left partition too.
    base = tuple((j, j+1) for j in range(1, 128))
    c = case((b"\x01\x03", b"\x01", b"\x02\x04"), base)
    stages = tuple(Stage(j, ((i, b"\x01"),)) for j, i in enumerate((1, 0, 2)))
    p = Plan(0, 2, 0, 3, ((1, 3, 1), (2, 4, 1)), stages)
    data = encode(c, p)
    _, _, stats = audit(c, p, data)
    require(stats["alias"] == stats["reuse"] == 1, "alias then reuse")
    for end in range(len(data)):
        reject(c, data[:end])
    reject(c, data+b"\0")
    for at, value in ((0, 0), (3, 0), (6, 3), (8, 2), (11, 0), (21, 1), (22, 1)):
        bad = bytearray(data)
        bad[at] = value
        reject(c, bytes(bad))

    # A repeated zero delta is rejected even if the positions, supports
    # and terminal size would otherwise be valid.
    reject(case((b"\x01", b"\x02")), bytes((2,0, 0,1, 1,0, 0,0,1, 0,1, 1,0, 1,0,2)))
    # Groups with 256+1 rows of equal width, all short tails, upper width
    # limit, terminal unaligned halfword, maximum physical ID and alias y.
    rows = tuple([b""]*257+[bytes(range(1, w+1)) for w in range(1, 129)])
    c = case(rows)
    p = Plan(0, 0, 0, sum(map(len, rows)), (), (Stage(0, tuple(enumerate(rows))),))
    _, h, stats = audit(c, p, encode(c, p))
    require(stats["groups"] == 130 and stats["full_groups"] == 1, "group split")
    c = case((b"\x01\x03", b"\xff"), base)
    p = Plan(0, 1, 0, 2, ((1, 3, 3),),
             (Stage(0, ((1, b"\xff"),)), Stage(1, ((0, b"\x03"),))))
    _, h, stats = audit(c, p, encode(c, p))
    high = 2*(1+stats["stages"]+stats["groups"]+c.m)
    require(stats["alias"] == 1 and (len(h)-high)%4 == 2, "terminal halfword")
    print("checked widths 0..128, 256+1, endpoint reuse, truncation and mutations")


if __name__ == "__main__":
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true")
    parser.add_argument("--fixtures", action="store_true")
    parser.add_argument("--verbose", action="store_true")
    parser.add_argument("--scanner-check", action="store_true", help="check per-stage ARM source models")
    parser.add_argument("--saved", action="store_true", help="also verify results/row-order/emit/plans.csv")
    args = parser.parse_args()
    if (args.saved or args.scanner_check or args.verbose) and not args.fixtures:
        parser.error("saved, scanner-check and verbose need --fixtures")
    if args.check or not args.fixtures:
        checks()
    if args.fixtures:
        fixtures(args.verbose, args.scanner_check, args.saved)
