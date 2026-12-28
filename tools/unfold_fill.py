"""Cost and byte-level oracle for zero-padded ribbon rows, with at most 256 slots.

Run python3 -B tools/unfold_fill.py --check --fixtures. No timing measurements.
"""
import argparse
import csv
from collections import Counter
from functools import lru_cache
from itertools import product
import struct
import sys

from ribbon_oracle import (Decoder, FIXTURES, LINES, PLAIN, REPEAT, RESULTS, Panel, _header,
                           require, unpack_frame)
from unfold_cost import Price, band as band_of, step_cost as price

BASE = ("greedy", "cross", "expand")
MODES = ("exact", "block", "look", "drop", "carry", "price", "tiny")


def prefix(pairs, flip):
    data = bytes([len(pairs)]) + b"".join(bytes(pair) for pair in pairs) + flip.to_bytes(16, "little")
    return data + bytes(-len(data) % 4)


def slot(panel, limit=255, counts=None):
    """A bounded set of labels which could hold the bias after all sums exist.

    At run time each live set is the nonzero part of sproutBlock.mask, so
    this check can run alongside the scatter. Here it is replayed from rows.
    """
    origin = 128+len(panel.pairs)
    if not panel.flip:
        return origin
    if origin < 255:
        return origin+1
    if counts is None:
        counts = Counter()
    counts["tracked"] += 1
    candidates = []
    for i in range(0, len(panel.rows), 32):
        live = set(b"".join(panel.rows[i:i+32]))
        counts["marks"] += len(live)
        if not i:
            for j in range(origin):
                counts["initial"] += 1
                if j not in live:
                    candidates.append(j)
                    if len(candidates) == limit:
                        break
        else:
            counts["tests"] += len(candidates)
            candidates = [j for j in candidates if j not in live]
    return min(candidates, default=None)


def remove_last(panel):
    """Simple comparator which makes room without a dead-ID certificate."""
    if len(panel.pairs) != 127 or not panel.flip:
        return panel, 0
    pair, others = panel.pairs[-1], panel.pairs[:-1]
    out, opened = [], 0
    for ids in panel.rows:
        if ids and ids[-1] == 254:
            ids = bytes(sorted(ids[:-1]+bytes(pair)))
            opened += 1
        out.append(ids)
    return panel._replace(pairs=others, prefix=prefix(others, panel.flip), rows=out), opened


def one(w):
    return PLAIN[w] if w < 4 or w > 8 else LINES[1, w, True]


def best(rows, bounded=False, allow=True, counts=None):
    """Minimize scan. Optional no-growth guard and no mixing of empty rows."""
    back, costs, run = [], [0], 0
    probes = 0
    for end, ids in enumerate(rows, 1):
        w = len(ids)
        step = one(w)
        cost = costs[-1]+step.scan
        if w <= 8:
            high, raw = w, w
            for n in range(2, min(end, 4)+1):
                probes += 1
                t = len(rows[end-n])
                if t > 8 or bounded and (not w or not t):
                    break
                raw += t
                high = max(t, high)
                fill = n*high-raw
                if not high or fill and not allow or bounded and fill >= n:
                    continue
                line = LINES[n, high, True]
                trial = costs[end-n]+line.scan
                if trial < cost:
                    cost, step = trial, line
            run = min(run+1, 255) if end > 1 and rows[end-2] == ids else 1
            if run > 1:
                repeat = REPEAT[run, w]
                trial = costs[end-run]+repeat.scan
                if trial < cost:
                    cost, step = trial, repeat
        else:
            run = 0
        costs.append(cost)
        back.append(step)
    if counts is not None:
        counts["probes"] += probes
    end, steps = len(rows), []
    while end:
        step = back[end-1]
        steps.append(step)
        end -= step.n
    return steps[::-1]


def by_price(rows, counts):
    """Unrestricted zero fill on 0..8 only. Window length at most 36.

    Remember a cheapest start for a repeat, not necessarily the earliest.
    Rounding 3/7 up to 4/8 is useful for n < 4 in this model.
    """
    costs = [0]
    back = []
    start = None
    for end, ids in enumerate(rows, 1):
        t = len(ids)
        w = t+int(t in (3, 7))
        step = PLAIN[w]
        cost = costs[-1]+price(step)
        if t <= 8:
            high = t
            for n in range(2, min(end, 4)+1):
                counts["probes"] += 1
                high = max(high, len(rows[end-n]))
                if high > 8:
                    break
                if not high:
                    continue
                width = high+int(n != 4 and high in (3, 7))
                group = LINES[n, width, True]
                trial = costs[end-n]+price(group)
                if trial < cost:
                    cost, step = trial, group
        if end >= 2 and t <= 8 and rows[end-2] == ids:
            if start is None or costs[end-2] < costs[start]:
                start = end-2
            repeat = REPEAT[end-start, w]
            trial = costs[start]+price(repeat)
            if trial < cost:
                cost, step = trial, repeat
        else:
            start = None
        costs.append(cost)
        back.append(step)
    end, out = len(rows), []
    while end:
        step = back[end-1]
        out.append(step)
        end -= step.n
    return out[::-1]


def size(groups):
    return sum(2+s.w if s.kind == "repeat" else 1+s.n*s.w for s in groups)


def append_groups(out, groups, rows, first, counts):
    """Merge the two adjacent runs when doing so saves scan and fits."""
    if out and groups and rows[first-1] == rows[first]:
        a, b = out[-1], groups[0]
        if (a.kind == "repeat" or a.n == 1) and (b.kind == "repeat" or b.n == 1) and a.w == b.w <= 8:
            n = a.n+b.n
            new = [REPEAT[min(n, 255), a.w]]
            if n > 255:
                new.append(one(a.w) if n == 256 else REPEAT[n-255, a.w])
            if sum(s.scan for s in new) < a.scan+b.scan and size(new) <= size([a, b]):
                out.pop()
                out.extend(new)
                counts["joins"] += 1
                groups = groups[1:]
    out.extend(groups)


def carry(rows, weighted, counts):
    """Carry at most four unpadded short rows plus one pending repeat.

    The count-only reservation checks deliberately ignore any saving from
    append_groups. Neither the future rows nor the final term count is used
    to choose a group.
    """
    out, first, raw, consumed = [], 0, 0, 0
    for lo in range(0, len(rows), 32):
        block = rows[first:lo+32]
        require(1 <= len(block) <= 36, "carry window")
        groups = by_price(block, counts) if weighted else best(block, counts=counts)
        keep = 0
        if lo+32 < len(rows):
            while groups and keep+groups[-1].n <= 4 and groups[-1].w <= 8:
                keep += groups.pop().n
        done = block[:len(block)-keep]
        raw += sum(map(len, done))
        limit = min(first+len(done)+raw, 4*raw+2*(1+lo//32))
        if consumed+size(groups) > limit:
            groups = best(done, bounded=True, counts=counts)
            counts["repair"] += 1
        consumed += size(groups)
        require(consumed <= limit, "carry reservation")
        append_groups(out, groups, rows, first, counts)
        counts["carried"] += keep
        first += len(done)
    require(first == len(rows), "carry finish")
    return out


@lru_cache(None)
def local(widths):
    """Minimize over a horizon of at most four rows, no repeated IDs assumed."""
    if not widths:
        return 0, 0
    choices = []
    for n in range(1, len(widths)+1):
        w = max(widths[:n])
        if n*w-sum(widths[:n]) < n:
            line = one(w) if n == 1 else LINES[n, w, True]
            choices.append((line.scan + local(widths[n:])[0], -n))
    score, neg = min(choices)
    return score, -neg


def index(widths):
    # Successive ranges [0,8), [8,72), [72,584), [584,4680).
    key = 0
    for w in widths:
        key = 8*key + w
    return key-1


@lru_cache(None)
def table():
    lut = bytearray(1170)
    for n in range(1, 5):
        for widths in product(range(1, 9), repeat=n):
            key = index(widths)
            lut[key >> 2] |= (local(widths)[1]-1) << (2*(key & 3))
    return bytes(lut)


@lru_cache(None)
def relative(widths):
    """Best relative price when each group fits its original bytes."""
    if not widths:
        return 0, 0
    options = [(price(PLAIN[widths[0]])+relative(widths[1:])[0], -1)]
    for n in range(2, len(widths)+1):
        w = max(widths[:n])
        if n*w-sum(widths[:n]) < n:
            # A further increase of w would require at least n extra IDs.
            options.append((price(LINES[n, w, True])+relative(widths[n:])[0], -n))
    cost, neg = min(options)
    return cost, -neg


def deficit_key(a, b, c):
    w = max(a, b, c)
    return 11*w-a-4*b-6*c


@lru_cache(None)
def tiny_table():
    """One 32-bit word per maximum width. Only 3-row decisions need a LUT."""
    lut = [0]*8
    for widths in product(range(1, 9), repeat=3):
        w = max(widths)
        if 3*w-sum(widths) <= 2:
            lut[w-1] |= relative(widths)[1] << (2*deficit_key(*widths))
    return tuple(lut)


def tiny_take(widths, counts):
    n = len(widths)
    while n > 1 and n*max(widths[:n])-sum(widths[:n]) >= n:
        n -= 1
    if n == 3:
        counts["probes"] += 1
        key = deficit_key(*widths[:3])
        return (tiny_table()[max(widths[:3])-1] >> (2*key)) & 3
    return n


def look(rows, counts, tiny=False):
    """Immediate repeat first. Otherwise commit only the first step of the LUT."""
    out = []
    i = 0
    while i < len(rows):
        w = len(rows[i])
        step = PLAIN[w] if tiny else one(w)
        if w <= 8:
            j = i+1
            while j < len(rows) and rows[j] == rows[i]:
                j += 1
            if j > i+1:
                step = REPEAT[j-i, w]
            elif w:
                widths = [w]
                while len(widths) < 4 and i+len(widths) < len(rows):
                    t = len(rows[i+len(widths)])
                    if not 1 <= t <= 8:
                        break
                    widths.append(t)
                if tiny:
                    n = tiny_take(widths, counts)
                else:
                    key = index(widths)
                    n = 1 + (table()[key >> 2] >> (2*(key & 3)) & 3)
                    counts["probes"] += 1
                if n > 1:
                    step = LINES[n, max(widths[:n]), True]
        out.append(step)
        i += step.n
    return out


def plan(rows, method, allow, counts):
    if any(len(ids) == 128 for ids in rows):
        return [PLAIN[len(x)] for x in rows]
    if method == "exact":
        return best(rows, allow=allow, counts=counts)
    if method in ("carry", "price") and allow:
        return carry(rows, method == "price", counts)
    out = []
    for i in range(0, len(rows), 32):
        block = rows[i:i+32]
        if method == "tiny" and allow:
            append_groups(out, look(block, counts, True), rows, i, counts)
        elif method in ("look", "drop") and allow:
            out.extend(look(block, counts))
        else:
            out.extend(best(block, True, allow, counts))
    return out


def pack(panel, steps, z, counts):
    origin = 128+len(panel.pairs)
    low, top = bytearray(panel.prefix), bytearray()
    require(low == prefix(panel.pairs, panel.flip) and low[-1] == 0, "prefix")
    i = 0
    for step in steps:
        kind, n, w, h, instructions = step
        top.append(h & 255)
        counts["scan"] += instructions
        counts["score"] += price(step)
        counts["groups"] += 1
        if kind == "repeat":
            top.append(n)
            counts["repeats"] += 1
        cut = w if kind == "cross" else w & ~3
        for j in range(i, i+(1 if kind == "repeat" else n)):
            row = panel.rows[j]
            diff = w-len(row)
            require(diff >= 0 and (not diff or z is not None), "missing zero")
            counts["filled"] += diff
            counts["terms"] += w
            counts["padded_rows"] += bool(diff)
            row += bytes([origin])*diff
            low.extend(row[:cut])
            top.extend(row[cut:])
        i += n
    target = z if counts["filled"] else origin
    low[len(panel.prefix)-1] = target
    require(i == len(panel.rows) and len(low) % 4 == 0, "alignment")
    counts["moved"] = int(target != origin)
    counts["extra"] = 4 + 6*counts["moved"]
    counts["right_B"] = 8*(max(origin, target)+1)
    counts["left_B"] = len(low)+len(top)
    counts["tail_B"] = len(top)
    require(counts["left_B"] == len(panel.prefix)+counts["groups"]+counts["repeats"]+counts["terms"],
            "left size")
    return bytes(low + top[::-1])


def verify(panel, dec, data, counts):
    """Decode the actual stream. Check every term, bias and all four answers."""
    origin = 128+len(panel.pairs)
    lo, hi = len(panel.prefix), len(data)
    require(data[:lo-1] == panel.prefix[:-1] and not lo % 4, "dictionary bytes")
    z = data[lo-1]
    require(z <= min(255, origin+1), "physical slot")
    # dec may describe the original dictionary before removing its last pair.
    values = dec.values[:origin]+[dec.bias]
    if z == origin+1:
        values.append(None)
    if z != origin:
        values[z], values[origin] = values[origin], 0
    require(len(values)*8 == counts["right_B"] <= 2048, "right size")
    signed = all(len(ids) < 128 for ids in panel.rows)
    m = len(panel.rows)
    at = groups = terms = scan = padded = 0
    while at < m:
        require(lo < hi and not lo % 4, "cursor boundary")
        hi -= 1
        h = data[hi]
        if signed and h >= 128:
            h -= 256
        count = 0
        if -42 <= h <= -34:
            require(lo < hi, "repeat count")
            hi -= 1
            count = data[hi]
        kind, n, w = _header(h, count)
        groups += 1
        require(at+n <= m, "too many outputs")
        copies = kind == "repeat"
        cut = w if kind == "cross" else 4*(w//4)
        copies_read = 1 if copies else n
        q, r = (copies_read*cut)//4, copies_read*(w-cut)
        scan += 17*q+5*r
        scan += 13+2*q if kind == "plain" else 14+3*n if copies else 8+6*n
        for j in range(at, at+n):
            if not copies or at == j:
                require(lo+w <= hi, "endpoint overlap")
                ids = data[lo:lo+cut] + data[hi-(w-cut):hi][::-1]
                lo += cut
                hi -= w-cut
                seen, val = 0, values[z]
                terms += w
                for label in ids:
                    if label == origin:
                        require(z != origin or not panel.flip, "bias is not zero for arbitrary B")
                        padded += 1
                    else:
                        require(label < origin and label != z, "cleared live ID")
                        require(not seen & dec.support[label], "duplicate contribution")
                        seen |= dec.support[label]
                    val += values[label]
            base = panel.rows[j]
            require(ids == base+bytes([origin])*(w-len(base)), "row IDs")
            require(seen == panel.targets[j] and val == dec.answers[j], "output mismatch")
        at += n
    require(lo == hi, "trailing data")
    require((groups, terms, scan, padded) == tuple(counts[k] for k in ("groups", "terms", "scan", "filled")),
            "counter mismatch")


def evaluate(panel, method, decoder=None):
    before = panel
    counts = Counter()
    decoder = decoder or Decoder(panel)
    if method == "drop":
        panel, counts["opened"] = remove_last(panel)
    z = slot(panel, 255 if method == "exact" else 32, counts)
    counts["possible"] = int(z is not None)
    steps = plan(panel.rows, method, True, counts)
    if z is None:
        # A late failure is a safe restart. No candidate is used on these inputs.
        pos, need = 0, False
        for s in steps:
            need |= any(len(x) < s.w for x in panel.rows[pos:pos+s.n])
            pos += s.n
        if need:
            counts["restart"] = 1
            steps = plan(panel.rows, method, False, counts)
    data = pack(panel, steps, z, counts)
    verify(panel, decoder, data, counts)
    raw = sum(map(len, panel.rows))
    counts["raw"] = raw
    counts["removed"] = len(before.pairs)-len(panel.pairs)
    counts["work"] = counts["scan"] + counts["extra"]-14*counts["removed"]
    counts["blocks"] = (len(panel.rows)+31)//32
    if method != "exact":
        m = len(panel.rows)
        reserve = raw+m
        if panel.pairs or raw < 128:
            reserve = min(reserve, 4*raw+2*counts["blocks"])
        counts["reserve"] = len(panel.prefix)+reserve
        require(counts["left_B"] <= counts["reserve"], "reserve overflow")
    require(raw == sum(map(len, before.rows))+counts["opened"], "term change")
    return counts


def fixtures(verbose=False):
    with (RESULTS/"ribbon/plans.csv").open() as f:
        saved = {(r["case"], r["method"]): r for r in csv.DictReader(f)}
    totals, wins = {}, {}
    writer = None
    fields = ("left_B", "scan", "score", "terms", "groups", "repeats", "opened", "filled", "padded_rows",
              "possible", "moved", "restart", "extra", "work", "probes", "reserve", "tail_B", "blocks",
              "joins", "carried", "repair", "tracked", "marks", "initial", "tests", "removed")
    with (RESULTS/"sprout/cases.csv").open() as f:
        for row in csv.DictReader(f):
            panel = unpack_frame((FIXTURES/(row["case"]+".pmm1")).read_bytes(), row)
            decoder = Decoder(panel)
            band = band_of(row["band"])
            rec = {}
            for method in BASE:
                record = saved[panel.case, method]
                rec[method] = Counter({k: int(record[k]) for k in
                                       ("left_B", "scan", "terms", "groups", "repeats", "opened")})
                rec[method]["work"] = rec[method]["scan"]
                rec[method]["right_B"] = (129+len(panel.pairs))*8
                rec[method]["score"] = Price(**{k: int(record[k]) for k in Price.__annotations__ if k != "m"},
                                             m=len(panel.rows)).cost
            for method in MODES:
                rec[method] = evaluate(panel, method, decoder)
            for method, counts in rec.items():
                for b in (band, "all"):
                    totals.setdefault((b, method), Counter()).update(counts)
                    totals[b, method]["cases"] += 1
                    delta = rec["expand"]["work"]-counts["work"]
                    wins.setdefault((b, method), Counter())[(delta > 0)-(delta < 0)] += 1
                if verbose:
                    if writer is None:
                        writer = csv.writer(sys.stdout)
                        writer.writerow(("case", "band", "method", *fields, "right_B"))
                    writer.writerow((panel.case, band, method, *(counts[k] for k in fields), counts["right_B"]))
    require(totals["all", "exact"]["cases"] == 42, "input roster")
    if not verbose:
        print("band method cases", *fields, "less/equal/more_than_expand")
        for key, counts in sorted(totals.items()):
            print(*key, counts["cases"], *(counts[k] for k in fields),
                  "/".join(str(wins[key][s]) for s in (1, 0, -1)))


def synthetic(rows, d=127, flip=3):
    """All 255 IDs can occur. Pair j is columns (0,j+1)."""
    pairs = tuple((0, j+1) for j in range(d))
    supports = [1 << j for j in range(128)]
    supports.extend(1 | (1 << y) for x, y in pairs)
    rhs = bytes((29*j+128) & 255 for j in range(512))
    lanes = list(struct.iter_unpack("4b", rhs))
    expected, targets = bytearray(), []
    for ids in rows:
        x = 0
        for j in ids:
            require(not x & supports[j], "toy columns overlap")
            x |= supports[j]
        targets.append(x)
        active = x ^ flip
        vals = [sum(lane[c] for j, lane in enumerate(lanes) if active >> j & 1) for c in range(4)]
        expected.extend(struct.pack("<4i", *vals))
    return Panel("toy", prefix(pairs, flip), pairs, rows, list(map(int.bit_count, targets)),
                 targets, flip, rhs, bytes(expected))


@lru_cache(None)
def brute(widths, bounded, weighted):
    """Every group length and target width, equal widths mean equal rows."""
    if not widths:
        return 0
    costs = []
    for n in range(1, len(widths)+1):
        part = widths[:n]
        suffix = brute(widths[n:], bounded, weighted)
        for w in range(max(part), 9):
            opts = []
            if n == 1 and (not bounded or w == part[0]):
                opts.append(PLAIN[w])
            if w and (not bounded or min(part) and w*n-sum(part) < n):
                opts += [LINES[n, w, False], LINES[n, w, True]]
            if n >= 2 and min(part) == max(part) and (not bounded or w == part[0]):
                opts.append(REPEAT[n, w])
            costs.extend(suffix+(price(v) if weighted else v.scan) for v in opts)
    return min(costs)


@lru_cache(None)
def different(widths):
    """Minimum for distinct rows (ties in width need not imply equal IDs)."""
    if not widths:
        return 0
    opts = [one(widths[0]).scan + different(widths[1:])]
    for n in range(2, len(widths)+1):
        w = max(widths[:n])
        if w:
            opts.append(LINES[n, w, True].scan+different(widths[n:]))
    return min(opts)


def check():
    lut, covered = table(), set()
    limits = [0]*5
    tiny = Counter()
    for n in range(1, 5):
        for widths in product(range(9), repeat=n):
            rows = [bytes(t) for t in widths]
            for bounded in (False, True):
                steps = best(rows, bounded)
                require(sum(s.scan for s in steps) == brute(widths, bounded, False),
                        f"scan optimum {widths}, bounded={bounded}")
            require(sum(map(price, by_price(rows, Counter()))) == brute(widths, False, True),
                    f"price optimum {widths}")
            w = max(widths)
            if n > 1 and w:
                line = LINES[n, w, True].scan
                split = min(different(widths[:k])+different(widths[k:]) for k in range(1, n))
                if line < split:
                    limits[n] = max(limits[n], n*w-sum(widths))
                require(line >= 3+different(widths[:-1]), "unbounded repeat reduction")
                if min(widths) and n*w-sum(widths) < n:
                    require(line >= 3+local(widths[:-1])[0], "bounded repeat reduction")
            if min(widths):
                key = index(widths)
                require(key not in covered, "key collision")
                covered.add(key)
                take = (lut[key >> 2] >> (2*(key & 3)) & 3)+1
                require(take == local(widths)[1], "look-up round trip")
                if n*w-sum(widths) < n:
                    tiny[n] += 1
                    take = tiny_take(widths, Counter())
                    tiny["partial"] += take < n
                    require(take == relative(widths)[1], "relative short rule")
    require(tiny == Counter({1: 8, 2: 22, 3: 68, 4: 222, "partial": 20}), "tiny population")
    keys = {a+4*b+6*c for a,b,c in product(range(3), repeat=3) if a+b+c <= 2}
    require(len(keys) == 10 and max(keys) == 12, "deficit keys")
    require(covered == set(range(4680)) and limits[2:] == [2, 4, 6], "small bounds")
    for n in (1, 2, 31, 32, 33, 63, 64, 65, 254, 255, 256, 257, 510, 511):
        for ids in (b"", b"\x80", b"\x01\x02\x03", bytes(range(1, 9))):
            p = synthetic([ids]*n)
            for mode in MODES:
                evaluate(p, mode)
    a, b = b"\x80", b"\x01\x02"
    for d, flip in ((126, 3), (127, 0), (127, 3)):
        p = synthetic([a, b], d, flip)
        stats = evaluate(p, "carry")
        require(stats["filled"] == 1 and stats["moved"] == int(bool(flip)), "slot move")
    p = synthetic([a, b])
    counts = Counter()
    data = bytearray(pack(p, best(p.rows), slot(p), counts))
    require(data[len(p.prefix)-1] == 0, "a used child can be a dead final slot")
    for corrupt in (1, 128, 255):
        data[len(p.prefix)-1] = corrupt
        try:
            verify(p, Decoder(p), data, counts)
        except ValueError:
            continue
        raise ValueError("invalid origin accepted")
    anchor = bytes(range(1, 10))
    for stop in (80, 255):
        # All 32 early witnesses are invalidated later. There may nevertheless
        # be an unused ID when every possible witness is retained.
        p = synthetic([a, b]+[anchor]*30+[bytes([j]) for j in range(stop)])
        require(slot(p, 32) is None and (slot(p) is None) == (stop == 255), "late witness")
        require(evaluate(p, "carry")["restart"] == 1, "restart on collision")
    p = synthetic([a, b]+[anchor]*30+[bytes([254])])
    require(evaluate(p, "drop")["opened"] == 1, "remove last parent")
    for mode in MODES:
        p = synthetic([a[:0], b, bytes(range(128))], 0, 0)
        require(evaluate(p, mode)["filled"] == 0, "unsigned fallback")
    print("verified 7380 width lists, 4680 LUT entries, boundaries, slot moves and restart")


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("--check", action="store_true")
    cli.add_argument("--fixtures", action="store_true")
    cli.add_argument("--cases", action="store_true")
    args = cli.parse_args()
    if args.check or not (args.fixtures or args.cases):
        check()
    if args.fixtures or args.cases:
        fixtures(args.cases)
