"""Re-cover positive centered rows. Count work and check identities, never time a kernel."""
import argparse
from collections import Counter
from hashlib import sha256
from heapq import heapify, heappop, heappush, nsmallest
from itertools import combinations
from random import Random

from fixed_sum_rival import BASE, BANDS, BYTE, FIXTURES, K, bits, inputs, read, require

BIAS = BASE.parent / "bias"
ASCII = bytes.maketrans(b"\0\1", b"01")


def price(n, loop=19, tail=5):
    return loop*(n//4) + tail*(n % 4)


def summary(h, d, wide=False):
    m = sum(h.values())
    total = sum(n*c for n, c in h.items())
    k = 1607+14*d if d else 1586
    base = k+13*m
    prefix = (18 if wide else 17)+2*d
    # Align the word stream immediately after the dictionary.
    left = prefix+2*total+m if wide else ((prefix+3) & ~3)+total+m
    return Counter(
        rows=m, terms=total, pairs=d, left=left, work=8*(129+d),
        early=base+6*total-sum(c for n, c in h.items() if n % 2),
        narrow=base+sum(c*price(n) for n, c in h.items()),
        slow=base+sum(c*price(n, 19, 7) for n, c in h.items()),
        offsets=base+sum(c*price(n, 18, 4) for n, c in h.items()),
        table_read=8*(m+total+2*d))


def columns(entries, m, width):
    # Equal rows can be placed consecutively before making incidence bitsets.
    cols = [bytearray(m) for _ in range(width)]
    pos = 0
    for tokens, n in entries:
        val = b"\1"*n
        for i in bits(tokens):
            cols[i][pos:pos+n] = val
        pos += n
    require(pos == m, "row count")
    return [int(col.translate(ASCII), 2) for col in cols]


def planes_of_counts(occ):
    """Bit-sliced addition of all final token incidence sets."""
    planes = []
    for rem in occ:
        j = 0
        while rem:
            if j == len(planes):
                planes.append(0)
            planes[j], rem = planes[j] ^ rem, planes[j] & rem
            j += 1
    return planes


def histogram(occ, m):
    planes = planes_of_counts(occ)
    h = {}
    for n in range(1 << len(planes)):
        rows = (1 << m)-1
        for j, x in enumerate(planes):
            rows &= x if n >> j & 1 else ~x
        if rows:
            h[n] = rows.bit_count()
    require(sum(h.values()) == m and max(h) <= K, "bad row lengths")
    return h


def row_lengths(occ, m):
    out = bytearray(m)
    for j, plane in enumerate(planes_of_counts(occ)):
        for i, flag in enumerate(format(plane, f"0{m}b")):
            if flag == "1":
                out[i] |= 1 << j
    return bytes(out)


def reorder(c, m, counts):
    """Map each original row to one representative in the grouped incidence sets."""
    rep = {}
    start = 0
    for x, n in counts.items():
        rep[x] = start
        start += n
    source = (FIXTURES/(c+".pmm1")).read_bytes()[64:64+128*m]
    return [rep[int.from_bytes(bytes(BYTE[source[j:j+8]] for j in range(i, i+128, 8)),
                               "little")] for i in range(0, 128*m, 128)]


def tiled(stats, lengths):
    """Independent secondary model by contest_prior, preserving 256-row tiles."""
    m = stats["rows"]
    d = stats["pairs"]
    k = 1607+14*d if d else 1586
    tiles = (m+255)//256
    groups = sum(len(set(lengths[i:i+256])) for i in range(0, m, 256))
    stats.update(tiles=tiles, groups=groups,
                 tile_ops=k+10*m+4*stats["terms"]+12*groups+5*tiles,
                 tile_left=stats["left"]+2*groups+tiles)


def banks(stats, codes):
    """Two byte-ID streams per row. Every row pays for both, even if empty."""
    m, d = stats["rows"], stats["pairs"]
    low, high = histogram(codes[:256], m), histogram(codes[256:], m)
    k = 1607+14*d if d else 1586
    require(sum(n*c for h in (low, high) for n, c in h.items()) == stats["terms"], "banks")
    stats.update(bank_ops=k+20*m+sum(c*price(n) for h in (low, high) for n, c in h.items()),
                 bank_left=((18+2*d+3) & ~3)+2*m+stats["terms"])


def validate(source, masks, occ):
    """Every input column must be covered once and only once on the same rows."""
    seen = [0]*len(source)
    require(len(masks) == len(occ), "dictionary size")
    for mask, rows in zip(masks, occ):
        for j in bits(mask):
            require(not (seen[j] & rows), "row overlap")
            seen[j] |= rows
    require(seen == source, "incorrect support")


def contract(source, pairs):
    occ = source.copy()
    masks = [1 << i for i in range(len(source))]
    uses = []
    for i, j in pairs:
        require(0 <= i < j < len(occ) and not masks[i] & masks[j], "illegal pair")
        both = occ[i] & occ[j]
        occ[i] ^= both
        occ[j] ^= both
        occ.append(both)
        masks.append(masks[i] | masks[j])
        uses.append(both.bit_count())
    # Direct uses plus all (possibly indirect) uses as a child recover the
    # counts at creation. A topological reverse sweep counts no row twice.
    counts = [u.bit_count() for u in occ]
    for k in reversed(range(len(pairs))):
        i, j = pairs[k]
        counts[i] += counts[k+len(source)]
        counts[j] += counts[k+len(source)]
    require(counts == [u.bit_count() for u in source]+uses, "conservation")
    return occ, masks, uses


def exchange(occ, pairs):
    """Replace P=X+Y, A, B with X+A and Y+B, in creation order."""
    out = occ.copy()
    links = [[] for _ in out]
    for p, (x, y) in enumerate(pairs, K):
        links[x].append((p, y))
        links[y].append((p, x))
    checks = hits = gain = 0
    for p, (x, y) in enumerate(pairs, K):
        for u, a in links[x]:
            for v, b in links[y]:
                if a == b or a == y or b == x:
                    continue
                checks += 1
                rows = out[p] & out[a] & out[b]
                if rows:
                    require(len({p, a, b, u, v}) == 5, "invalid exchange")
                    hits += 1
                    gain += rows.bit_count()
                    for t in (p, a, b, u, v):
                        out[t] ^= rows
    return out, Counter(checks=checks, hits=hits, local_gain=gain)


class Cover:
    """Exact maximum saving over disjoint compatible non-singleton symbols."""

    def __init__(self, masks, k):
        self.k = k
        self.masks = masks[k:]
        self.save = [x.bit_count()-1 for x in self.masks]
        self.neighbors = []
        self.escaping = []
        incident = [0]*k
        for i, x in enumerate(self.masks):
            for j in bits(x):
                incident[j] |= 1 << i
            self.neighbors.append(sum(1 << j for j, y in enumerate(self.masks) if x & y))
            self.escaping.append(sum(1 << j for j, y in enumerate(self.masks) if x & y and y & ~x))
        self.full = (1 << len(self.masks))-1
        self.allowed = []
        for j in range(0, k, 8):
            block = [0]
            for mask in incident[j:j+8]:
                block += [x | mask for x in block]
            self.allowed.append([self.full ^ x for x in reversed(block)])
        self.memo = {0: (0, 0)}
        self.branch = self.split = self.force = 0

    def eligible(self, x):
        s = self.full
        for tab in self.allowed:
            s &= tab[x & 255]
            x >>= 8
        return s

    def solve(self, s):
        old = self.memo.get(s)
        if old is not None:
            return old
        i = s.bit_length()-1
        bit = 1 << i
        near = self.neighbors[i]
        if not s & self.escaping[i]:
            # Every conflicting symbol lies entirely inside this one.
            gain, pick = self.solve(s & ~near)
            result = gain+self.save[i], pick | bit
            self.force += 1
        else:
            part = front = bit
            while front:
                reach = 0
                for j in bits(front):
                    reach |= self.neighbors[j]
                front = s & reach & ~part
                part |= front
            if part != s:
                a, u = self.solve(part)
                b, v = self.solve(s ^ part)
                result = a+b, u | v
                self.split += 1
            else:
                a, u = self.solve(s & ~near)
                result = max((a+self.save[i], u | bit), self.solve(s ^ bit))
                self.branch += 1
        self.memo[s] = result
        return result

    def encode(self, x):
        gain, selected = self.solve(self.eligible(x))
        left = x
        for i in bits(selected):
            mask = self.masks[i]
            require(left & mask == mask, "infeasible selection")
            left ^= mask
        result = left | (selected << self.k)
        require(result.bit_count() == x.bit_count()-gain, "saving")
        return result


def endpoint_bound(occ, offers, budget, quota):
    """Pay once for any marked endpoint in a row. Charge labels on the rest."""
    rows = occ.copy()
    neighbors = [[] for _ in rows]
    bound = budget * quota
    for neg, i, j in offers:
        if -neg > quota:
            neighbors[i].append(j)
            neighbors[j].append(i)
            bound += -neg-quota
    for i in sorted(range(len(rows)), key=lambda j: -len(neighbors[j])):
        if len(neighbors[i]) < 2:
            continue
        seen = shared = 0
        active = []
        for j in neighbors[i]:
            both = rows[i] & rows[j]
            excess = both.bit_count()-quota
            if excess > 0:
                shared |= seen & both
                seen |= both
                active.append((both, excess))
        if shared:
            drop = sum(min(n, (shared & both).bit_count()) for both, n in active)
            if drop > shared.bit_count():
                bound -= drop-shared.bit_count()
                rows[i] ^= shared
    return bound


def extend(occ, masks, limit=383, cutoff=10, extra=None):
    """Additional nodes can use any original byte IDs, never one another."""
    out = occ.copy()
    new_masks = masks.copy()
    heap = []
    stats = Counter()
    require(127 < limit <= 383 and cutoff >= 0 and len(occ) == len(masks) <= 255, "budget")
    if len(out) != 255:
        return out, new_masks, stats
    budget = K+limit-len(out)
    live = [i for i, x in enumerate(occ) if x.bit_count() > cutoff]
    for i, j in combinations(live, 2):
        n = (occ[i] & occ[j]).bit_count()
        stats["offers"] += 1
        if n > cutoff:
            heap.append((-n, i, j))
    top = nsmallest(budget, heap)
    bound = -sum(x[0] for x in top) + cutoff*max(0, budget-len(heap))
    quota = -top[-1][0] if len(top) == budget else cutoff
    certified = min(endpoint_bound(occ, heap, budget, q)
                    for q in {quota, max(cutoff, quota//2)})
    heapify(heap)
    while heap and len(out) < K+limit:
        score, i, j = heappop(heap)
        common = out[i] & out[j]
        n = common.bit_count()
        stats["rechecks"] += 1
        if n != -score:
            if n > cutoff:
                heappush(heap, (-n, i, j))
            continue
        require(not (masks[i] & masks[j]) and j <= 254, "extension address")
        bound = min(bound, 2*stats["extra_gain"]+budget*n)
        out[i] ^= common
        out[j] ^= common
        out.append(common)
        new_masks.append(masks[i] | masks[j])
        if extra is not None:
            extra.append((i, j))
        stats["extra_gain"] += n
    if len(out) < K+limit:
        bound = min(bound, 2*stats["extra_gain"]+budget*cutoff)
    else:
        stats["filled"] = 1
    stats["simple_bound"] = bound
    stats["bound"] = min(bound, certified)
    require(stats["bound"] >= stats["extra_gain"], "incorrect upper bound")
    return out, new_masks, stats


def fixture(r, rec, p, early, out_lengths=None):
    m = int(r["m"])
    counts, answers, right, base = inputs(r)
    require(sha256(rec).hexdigest() == r["recipe_sha"], "recipe digest")
    rec = rec[544:816]
    d = rec[0]
    require(int.from_bytes(rec[2:18], "little") == base and
            rec[1] == 0 and d == int(p["pairs"]), "center")
    pairs = [tuple(rec[18+2*i:20+2*i]) for i in range(d)]
    source = columns(((x ^ base, n) for x, n in counts.items()), m, K)
    occ, masks, uses = contract(source, pairs)
    require(all(n > 10 for n in uses), "frequency threshold")
    validate(source, masks, occ)
    old = summary(histogram(occ, m), d)
    require(old["terms"] == int(p["terms"]) == 2*int(r["loops"])+int(r["tail"]) and
            old["work"] == int(p["work_B"]) and old["early"] == early and
            int(p["left_B"]) == 17+2*d+m+old["terms"], "reference")
    swapped, stats = exchange(occ, pairs)
    validate(source, masks, swapped)
    local = summary(histogram(swapped, m), d)
    require(old["terms"]-local["terms"] == stats["local_gain"], "exchange total")
    cover = Cover(masks, K)
    initial = sum(right[i] for i in bits(base))
    values = [-v if base >> i & 1 else v for i, v in enumerate(right)]
    for i, j in pairs:
        values.append(values[i]+values[j])

    def encoded():
        for x, n in counts.items():
            code = cover.encode(x ^ base)
            require(initial+sum(values[i] for i in bits(code)) == answers[x], "output")
            yield code, n

    best = columns(encoded(), m, K+d)
    validate(source, masks, best)
    h = histogram(best, m)
    exact, offsets = summary(h, d), summary(h, d, True)
    require(exact["terms"] <= local["terms"] and exact["narrow"] <= local["narrow"],
            "wrong minimum")
    ext, ext_masks, bill = extend(best, masks)
    validate(source, ext_masks, ext)
    extra = []
    raw, raw_masks, raw_bill = extend(occ, masks, extra=extra)
    validate(source, raw_masks, raw)
    # Direct extensions really can be replayed with two bytes per pair.
    encoded_edges = bytes(x for pair in pairs+extra for x in pair)
    wire = (d+len(extra)).to_bytes(2, "little")+rec[2:18]+encoded_edges
    require(len(wire) == 18+2*int.from_bytes(wire[:2], "little"), "header length")
    replay = list(zip(wire[18::2], wire[19::2], strict=True))
    check, check_masks, q = contract(source, replay)
    require(raw == check and raw_masks == check_masks and all(u > 10 for u in q),
            "replay of direct extension")
    by_row = reorder(r["case"], m, counts)
    options = []
    for name, codes in (("wide", ext), ("direct", raw)):
        grouped = row_lengths(codes, m)
        lengths = bytes(grouped[i] for i in by_row)
        h = histogram(codes, m)
        require(Counter(lengths) == h, "tile reordering")
        variant = summary(h, len(codes)-K, True)
        tiled(variant, lengths)
        options.append(variant)
        if out_lengths is not None:
            out_lengths[name] = lengths
    wide, direct = options
    banks(direct, raw)
    if d == 127:
        for field in ("bound", "simple_bound"):
            raw_bill[field] = min(raw_bill[field], (old["terms"]-int(r["tail"]))//2)
        require(raw_bill["bound"] >= raw_bill["extra_gain"], "capacity")
    require(exact["work"] <= 2048 and wide["work"] <= 4096 and
            direct["work"] <= 4096 and exact["terms"]-wide["terms"] == bill["extra_gain"]
            and old["terms"]-direct["terms"] == raw_bill["extra_gain"], "extra terms")
    stats.update(bill)
    stats.update({"direct_"+k: v for k, v in raw_bill.items()})
    stats.update(unique=len(counts), force=cover.force, split=cover.split,
                 branch=cover.branch, states=len(cover.memo)-1, max_states=len(cover.memo)-1,
                 rare=sum(x.bit_count() <= 10 for x in occ[K:]),
                 hidden=sum(x == 0 for x in occ[K:]))
    return old, local, exact, offsets, wide, direct, stats


def cases():
    plans = {r["case"]: r for r in read(BASE/"plans.csv") if r["method"] == "center"}
    early = {r["case"]: int(r["insns"]) for r in read(BIAS/"arm/counts.csv")
             if r["method"] == "early" and r["phase"] == "full"}
    recipes = {r["case"]: bytes.fromhex(r["hex"]) for r in read(BASE/"recipes.csv")}
    for r in read(BIAS/"cases.csv"):
        c = r["case"]
        yield r, recipes[c], plans[c], early[c]


def fixtures(detail):
    groups = {name: [] for name in BANDS}
    # The four-way runner was measured separately after setting these prices.
    # Keep its wrapper overhead visible instead of refitting new kernels.
    path = BASE.parent/"quads/arm/counts.csv"
    jump = ({r["case"]: r for r in read(path)
             if r["phase"] == "full" and r["method"] == "jump"} if path.is_file() else None)
    for r, rec, p, e in cases():
        c = r["case"]
        band = r["band"]
        group = "pieces" if band.startswith("piece") else band if band in groups else "held"
        data = fixture(r, rec, p, e)
        if jump is not None:
            row, model = jump[c], data[0]
            gap = int(row["insns"])-model["narrow"]
            require(gap == (48 if model["pairs"] else 50) and int(row["left_B"]) == model["left"]
                    and int(row["work_B"]) == model["work"]
                    and int(row["work_read_B"]) == model["table_read"], "jump counter")
            data[-1].update(measured_jump=int(row["insns"]), jump_gap=gap)
        groups[group].append(data)
        if detail:
            print(c, *(v["terms"] for v in data[:3]), data[4]["terms"],
                  "nodes", data[0]["pairs"], data[4]["pairs"],
                  "states", data[-1]["states"], "offset commands", data[4]["offsets"],
                  "direct", data[5]["terms"], "tile commands", data[4]["tile_ops"], data[5]["tile_ops"])
    require({g: len(v) for g, v in groups.items()} == BANDS, "cohorts")
    groups["all"] = sum(groups.values(), [])
    for name, rows in groups.items():
        sums = [sum(col, Counter()) for col in zip(*rows)]
        sums[-1]["max_states"] = max(r[-1]["states"] for r in rows)
        print(name, len(rows), "rows", sums[0]["rows"])
        for tag, totals in zip(("base", "swap", "best", "offs", "wide", "direct"), sums):
            fields = ("offsets",) if tag in ("offs", "wide", "direct") else ("early", "narrow", "slow")
            if tag in ("wide", "direct"):
                fields += ("tiles", "groups", "tile_ops", "tile_left")
            if tag == "direct":
                fields += ("bank_ops", "bank_left")
            print(tag, *(k+"="+str(totals[k]) for k in
                  ("terms", "pairs", "left", "work", "table_read")+fields))
        print("wins local, best, extension", *(sum(x[i]["terms"] < x[j]["terms"] for x in rows)
                                               for i, j in ((1, 0), (2, 0), (4, 2))))
        print("best then extend vs direct, fewer/more",
              sum(x[4]["terms"] < x[5]["terms"] for x in rows),
              sum(x[4]["terms"] > x[5]["terms"] for x in rows))
        print("search", dict(sums[-1]))


def small_recipe(rows):
    """Independent brute-force pair trainer on small majority-zero instances."""
    m = sum(rows.values())
    src = columns(rows.items(), m, K)
    require(all(2*p.bit_count() <= m for p in src), "majority assumption")
    curr, edges = src.copy(), []
    while True:
        active = [i for i, x in enumerate(curr) if x]
        if len(active) < 2:
            break
        neg, u, v = min((-(curr[i] & curr[j]).bit_count(), i, j)
                        for i, j in combinations(active, 2))
        if neg >= -10:
            break
        edges.append((u, v))
        joined = curr[u] & curr[v]
        curr[u] ^= joined
        curr[v] ^= joined
        curr.append(joined)
    return src, edges


def counterexamples():
    # AB steals the middle of C-A-B-D. Replacing it by AC or BD alone
    # does not help. Both alternatives together do.
    rows = {3: 22, 5: 11, 10: 11, 15: 5, 0: 28}
    src, edges = small_recipe(rows)
    require(edges == [(0, 1), (0, 2), (1, 3)], "path recipe")
    occ, masks, uses = contract(src, edges)
    moved, stats = exchange(occ, edges)
    validate(src, masks, moved)
    require(uses == [27, 11, 11] and stats["local_gain"] == 5 and
            Cover(masks, K).encode(15).bit_count() == 2, "path exchange")
    # A hidden AB is still used once for every ABC. Both must be
    # expanded together to drop AB while retaining the original parse.
    src, edges = small_recipe({7: 12, 0: 12})
    occ, masks, uses = contract(src, edges)
    require(uses == [12, 12] and not occ[128] and
            sum(p.bit_count() for p in src)-sum(p.bit_count() for p in occ) == 24,
            "hidden uses")
    # C remains in both cases, so dropping the last pair is not an issue.
    for z, shared, expected in ((6, 1, [2, 2, -1]), (7, 3, [1, 1, -13])):
        a, b, c = 3, 12, 48
        rows = {a | b: shared, a | 192: 11-shared, b | 768: 11-shared, c: 12}
        src, edges = small_recipe(rows)
        require(edges == [(4, 5), (0, 1), (2, 3)], "deletion recipe")
        costs = []
        for omitted in ((), (a,), (b,), (a, b)):
            cost = 14*(3-len(omitted))
            for word, n in rows.items():
                w = word.bit_count()
                t = w-sum(x not in omitted and word & x == x for x in (a, b, c))
                cost += n*min(price(k, 19, z) for k in range(t, w+1))
            costs.append(cost)
        require([v-costs[0] for v in costs[1:]] == expected, "coupled deletion")


def check_cover():
    rng = Random(20261228)
    for _ in range(48):
        masks = [1 << i for i in range(8)]
        for _ in range(11):
            options = sorted({x | y for x, y in combinations(masks, 2)
                              if not x & y and x | y not in masks})
            masks.append(rng.choice(options))
        solver = Cover(masks, 8)
        simple = [0]
        for x in range(1, 256):
            simple.append(1+min(simple[x ^ m] for m in masks if x & m == m))
        for x, answer in enumerate(simple):
            require(solver.encode(x).bit_count() == answer, "independent exact cover")


def check_extension():
    # Brute force every subset of three labels and all row matchings.
    # Unused singleton placeholders make the ID range agree with the full experiment.
    rng = Random(20261229)
    labels = list(combinations(range(5), 2))
    for _ in range(28):
        rows = [rng.randrange(32) for _ in range(13)]
        src = columns(Counter(rows).items(), len(rows), 255)
        masks = [1 << i for i in range(255)]
        for b in (2, 3):
            optimum = 0
            for chosen in combinations(labels, b):
                support = [(1 << x) | (1 << y) for x, y in chosen]
                disjoint = [u | v for u, v in combinations(support, 2) if not u & v]
                score = sum(any(x & s == s for s in support) +
                            any(x & s == s for s in disjoint) for x in rows)
                optimum = max(optimum, score)
            for cutoff in (0, 2):
                out, masks2, stats = extend(src, masks, 127+b, cutoff)
                validate(src, masks2, out)
                got = stats["extra_gain"]
                require(got <= optimum <= stats["bound"], "matching certificate")
                if stats["filled"]:
                    require(2*got*b**b >= (b**b-(b-2)**b)*optimum, "budget guarantee")
                else:
                    require(2*got+b*cutoff >= optimum, "early guarantee")


def check_streams():
    """All row lengths, table endpoints, empty banks and unaligned header counts."""
    rng = Random(20261230)
    rows = [[], [0, 255], [256, 510], [0, 255, 256, 510]]
    rows.extend(rng.sample(range(511), n) for n in range(129))
    data = bytearray()
    for row in rows:
        for j in row:
            data.extend((8*j).to_bytes(2, "little"))
    data.extend(len(row) for row in reversed(rows))
    a, b = 0, len(data)
    for row in rows:
        b -= 1
        n = data[b]
        require(not a % 2 and a+2*n <= b, "offset layout")
        vals = [int.from_bytes(data[i:i+2], "little") for i in range(a, a+2*n, 2)]
        require(vals == [8*i for i in row] and all(v <= 4080 for v in vals), "offset IDs")
        a += 2*n
    require(a == b, "offset termination")
    words, rear = bytearray(), bytearray()
    for row in rows:
        for bank in (0, 1):
            ids = bytes(j & 255 for j in row if j >> 8 == bank)
            cut = len(ids) & ~3
            words.extend(ids[:cut])
            rear.append(len(ids))
            rear.extend(ids[cut:])
    data = words+rear[::-1]
    a, b = 0, len(data)
    for row in rows:
        ids = []
        for bank in (0, 1):
            b -= 1
            n = data[b]
            cut = n & ~3
            require(not a % 4 and a+n <= b, "bank layout")
            codes = data[a:a+cut]+data[b-(n-cut):b][::-1]
            ids.extend(bank*256+j for j in codes)
            a += cut
            b -= n-cut
        require(sorted(ids) == sorted(row), "bank IDs")
    require(a == b, "bank termination")


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("--fixtures", action="store_true", help="read 42 local PMM1 fixtures")
    cli.add_argument("--detail", action="store_true", help="print all per-input totals")
    args = cli.parse_args()
    counterexamples()
    check_cover()
    check_extension()
    check_streams()
    print("verified coupled deletion, hidden uses, 12,288 exact covers, 112 matching bounds and streams")
    if args.fixtures:
        fixtures(args.detail)
