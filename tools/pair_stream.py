"""Verify an alternative 4 KiB reader. Little-endian byte streams, no timers or writes."""
import argparse
from collections import Counter, defaultdict
from csv import DictReader
from functools import lru_cache
from hashlib import sha256
from itertools import chain, product
from random import Random
from struct import iter_unpack, pack, unpack_from

from fixed_sum_rival import BANDS, bits, encode4
from rival_review_iv import RAW, ROOT, center, entry, fixed, pad, require

SAVED = ROOT/"results/row-order/pairs512"
LENGTHS = {entry(t, 3): t for t in range(129)}
FIRST = 172
SPECIAL = [(t, h) for t in range(1, 5) for h in range(t+1)]
# Largest signed and joined-triple kernels. Profiles after "both" are
# diagnostics chosen after inspecting how often each body was used.
LIMITS = dict(p3=(0, 0), simple=(4, 0), bank=(4, 0), quad=(0, 4),
              both=(4, 4), trim=(2, 4), span8=(2, 8), top=(0, 0),
              topbank=(4, 0), join8=(0, 8), mix8=(4, 8), save8=(4, 8))
MODES = tuple(LIMITS)
UPPER = {"top", "topbank", "join8", "mix8", "save8"}


def boundary(mode):
    n = LIMITS[mode][0]
    return FIRST+n*(n+3)//2


def code_bytes(mode):
    if mode in ("p3", "top"):
        return 0
    # The additional range tests, indexed branch including an unreachable
    # word after it, and (where required) mask restoration. One trampoline
    # per body. Excludes optional alignment and assembler veneers.
    n, q = LIMITS[mode]
    count = 7+int(n != 0)
    count += sum((t+1)*(1+2+34+17*t+1) for t in range(1, n+1))
    count += sum(1+34+16*t+(4*t+2)//3+1-int(mode in UPPER and t % 3 != 0) for t in range(1, q+1))
    if mode == "save8":
        # Reserve unreachable branch slots for t=1..4, omit their joined bodies.
        count -= sum(34+16*t+(4*t+2)//3+1-int(t % 3 != 0) for t in range(1, 5))
    return count*4


def records(path):
    with path.open() as src:
        return list(DictReader(src))


def fixtures(only=None):
    extras = {r["case"]: r for r in records(SAVED/"extra.csv")}
    for r in records(SAVED/"cases.csv"):
        name, m = r["case"], int(r["m"])
        if only is not None and name not in only:
            continue
        frame = (RAW/(name+".pmm1")).read_bytes()
        end = 64+128*m
        at = end+512+((16*m+31) & ~31)
        book = frame[at:at+4*272]
        before, after, e = unpack_from("<IIH", book)
        require(sha256(book).hexdigest() == r["recipe_sha"] and
                (before, after, e) == tuple(int(r[k]) for k in ("hint", "after", "extra")),
                "book digest")
        d, keys, old, masks = center(frame, r)
        extra = book[10:10+2*e]
        require(sum(map(len, old)) == before and 0 <= e <= 256 and (not e or d == 127)
                and extra.hex() == extras[name]["hex"], "saved pairs")
        base = int.from_bytes(book[546:562], "little")
        right = [encode4(b) for b in iter_unpack("<4b", frame[end:end+512])]
        bias = sum(right[j] for j in bits(base))
        data = frame[end+512:end+512+16*m]
        require(sha256(data).hexdigest() == r["answer"], "output digest")
        values = [-v if base >> j & 1 else v for j, v in enumerate(right)]
        for i in range(d):
            x, y = book[562+2*i:564+2*i]
            values.append(values[x]+values[y])
        updates = []
        for j, (x, y) in enumerate(iter_unpack("BB", extra)):
            require(x < y <= 254 and not masks[x] & masks[y], "non-disjoint extra")
            updates.append(((1 << x) | (1 << y), 256+j))
            masks.append(masks[x] | masks[y])
            values.append(values[x]+values[y])

        # The table has the initial value at index 0. Selectors 1..255 are
        # original, 256..511 extended. Each tuple is already in sorted order.
        cache = {}
        rows = []
        for word, raw, target in zip(keys, old, iter_unpack("<4i", data), strict=True):
            if raw not in cache:
                low = sum(1 << (j-1) for j in raw)
                high = []
                for mask, value in updates:
                    if low & mask == mask:
                        low ^= mask
                        high.append(value)
                row = tuple(i+1 for i in bits(low))+tuple(high)
                cover = 0
                for i in row:
                    require(not cover & masks[i-1], "duplicate coefficient")
                    cover |= masks[i-1]
                require(cover ^ base == word, "wrong support")
                cache[raw] = (row, bias+sum(values[i-1] for i in row))
            row, got = cache[raw]
            require(got == encode4(target), "wrong four-column answer")
            rows.append(row)
        require(sum(map(len, rows)) == after, "wrong number of terms")
        b = r["band"]
        band = "pieces" if b.startswith("piece") else b if b in BANDS else "held"
        yield name, band, d+e, rows


def normal(t, n, mode, upper=False):
    if not n:
        return 0, 0
    words = (t+2)//3
    branch = 2 if mode not in ("p3", "top") and t <= 2 else 0
    header = 17 if not t else 13 if t <= 2 else 19
    row = 5 if not t else 10+4*t+words-int(upper and t <= 2)
    return header+branch+n*row, 2+n*(4*words+int(t == 0 or t >= 3))


def four(t, blocks, signed, upper=False):
    if not blocks:
        return 0, 0
    header = 19 if signed else 16
    words = t if signed else (4*t+2)//3
    embedded = int(upper and not signed and t % 3 != 0)
    return header+blocks*(34+16*t+words-embedded), 2+blocks*(4*words+4-embedded)


def select(t, bins, mode, upper=False, exhaustive=False):
    """At most three signed masks. A separate test also tries all subsets."""
    n = sum(bins)
    sizes = [v//4 for v in bins]
    masks = [0]
    if exhaustive and mode in ("bank", "both"):
        for h, size in enumerate(sizes):
            if size:
                masks += [x | 1 << h for x in masks]
    elif mode in ("simple", "bank", "both"):
        saved = 6+4*((t+2)//3)-t-4*int(upper and t <= 2)
        masks = [sum(1 << h for h, b in enumerate(sizes) if saved*b >= 19)]
        if mode != "simple":
            masks.append(sum(1 << h for h, b in enumerate(sizes) if b))
        if mode == "both":
            delta = (4*t+2)//3-t-int(upper and t % 3 != 0)
            masks.append(sum(1 << h for h, b in enumerate(sizes) if delta*b >= 19))
    best = None
    for mask in masks:
        signed, ops, left = 0, 0, 0
        for h in bits(mask):
            a, b = four(t, sizes[h], True)
            signed += sizes[h]
            ops += a
            left += b
        rest = n-4*signed
        for quad in ((0, rest//4) if mode in ("quad", "both") else (0,)):
            c, d = four(t, quad, False, upper)
            e, f = normal(t, rest-4*quad, mode, upper)
            key = ops+c+e, left+d+f, mask, quad
            if best is None or key < best:
                best = key
    return best


choose = lru_cache(maxsize=8192)(select)


def groups(tile, mode):
    high, joined = LIMITS[mode]
    qbase = boundary(mode)
    by_length = defaultdict(list)
    for i, row in enumerate(tile):
        by_length[len(row)].append((i, row))
    for t, items in sorted(by_length.items()):
        if not 1 <= t <= max(high, joined):
            yield entry(t, 3), items
            continue
        if t <= high:
            buckets = [[] for _ in range(t+1)]
            for pos, row in items:
                buckets[sum(x >= 256 for x in row)].append((pos, row))
            rule = "both" if joined else mode
            if mode in ("topbank", "save8"):
                rule = "bank"
        else:
            buckets, rule = [items], "quad"
        bins = tuple(map(len, buckets))
        _, _, mask, q = choose(t, bins, rule, mode in UPPER)
        rest = []
        for h, batch in enumerate(buckets):
            cut = len(batch) & ~3 if mask >> h & 1 else 0
            if cut:
                yield FIRST+SPECIAL.index((t, h)), batch[:cut]
            rest.extend(batch[cut:])
        if q:
            yield qbase+t-1, rest[:4*q]
        if 4*q < len(rest):
            yield entry(t, 3), rest[4*q:]


def trio(data, row, destination=None):
    for i in range(0, len(row), 3):
        word = sum(j << (9*slot) for slot, j in enumerate(row[i:i+3]))
        if destination is not None and i+3 >= len(row):
            require(word < 1 << 18, "position collides with term")
            word |= destination << 24
        data.extend(pack("<I", word))


def measure(rows, d, mode, verify=True, *, capture=False):
    require(verify or not capture, "capture requires reconstruction")
    stats = Counter(ops=fixed(d), left=pad(18+2*d), rows=len(rows),
                    terms=sum(map(len, rows)), work=8*(129+d))
    data, rear = bytearray(), bytearray()
    qbase = boundary(mode)
    upper = mode in UPPER
    for start in range(0, len(rows), 256):
        tile = rows[start:start+256]
        stats.update(tiles=1, ops=5, left=1)
        chunks = list(groups(tile, mode))
        require(1 <= len(chunks) <= 151, "group count")
        rear.append(len(chunks))
        for tag, items in chunks:
            n = len(items)
            t = len(items[0][1])
            if tag < FIRST:
                ops, left = normal(t, n, mode, upper)
                stats["check"] += t <= 2
            else:
                require(n % 4 == 0, "incomplete block")
                ops, left = four(t, n//4, tag < qbase, upper)
                stats["bank" if tag < qbase else "quad"] += n
                stats["blocks"] += n//4
                stats["special"] += 1
            stats.update(groups=1, ops=ops, left=left)
            if not verify:
                continue
            begin = len(rear)+len(data)
            reps = n if tag < FIRST else n//4
            rear.extend((tag, reps-1))
            if tag < FIRST:
                for pos, row in items:
                    if upper and t in (1, 2):
                        trio(data, [0]*(2-t)+list(row), pos)
                        continue
                    slots = [0]*(-t % 3)+list(row)
                    if t in (1, 2):
                        slots[0] = pos
                    else:
                        rear.append(pos)
                    trio(data, slots)
            elif tag < qbase:
                for pos, row in items:
                    rear.append(pos)
                    data.extend(abs(j-256) for j in row)
            else:
                for i in range(0, n, 4):
                    block = items[i:i+4]
                    embedded = upper and t % 3 != 0
                    rear.extend(pos for pos, _ in block[:3 if embedded else 4])
                    trio(data, list(chain.from_iterable(row for _, row in block)),
                         block[3][0] if embedded else None)
            require(len(rear)+len(data)-begin == left and len(data) % 4 == 0, "group cost")
    if verify:
        buf = bytes(data+rear[::-1])
        require(len(buf)+pad(18+2*d) == stats["left"], "stream size")
        got, count = unpack(buf, len(rows), d, mode)
        require(got == rows and count == stats["ops"], "stream contents or instruction count")
    if capture:
        return stats, buf
    return stats


def extract(word, slot, width):
    """AND with either LSL #3 or LSR #(width*slot-3) as its second operand."""
    s = width*slot-3
    return ((word >> s) if s >= 0 else (word << -s)) & (((1 << width)-1) << 3)


def unpack(buf, m, d, mode):
    lo, hi = 0, len(buf)
    out = [None]*m
    ops = fixed(d)
    qbase = boundary(mode)
    upper = mode in UPPER

    def byte():
        nonlocal hi
        require(lo < hi, "byte overrun")
        hi -= 1
        return buf[hi]

    def word():
        nonlocal lo
        require(lo % 4 == 0 and lo+4 <= hi, "word overrun")
        w = unpack_from("<I", buf, lo)[0]
        lo += 4
        return w

    def store(pos, row):
        i = start+pos
        require(i < m and out[i] is None, "overlapping destinations")
        require(all(1 <= x <= 128+d for x in row), "unassigned ID")
        require(all(y > x for x, y in zip(row, row[1:])), "not sorted")
        out[i] = tuple(row)

    for start in range(0, m, 256):
        ng = byte()
        require(1 <= ng <= 151, "group header")
        ops += 5
        for _ in range(ng):
            tag, reps = byte(), byte()+1
            if tag < FIRST:
                require(tag in LENGTHS, "invalid P3 branch")
                t = LENGTHS[tag]
                ops += 17 if t == 0 else 13 if t < 3 else 19
                if mode not in ("p3", "top") and tag >= 169:
                    ops += 2
                for _ in range(reps):
                    if upper and 0 < t < 3:
                        v = word()
                        require(v & 0xfc0000 == 0, "low address bits")
                        store((v >> 20)//16, [extract(v, s, 9)//8 for s in range(2-t, 2)])
                        ops += 1+4*t+9
                        continue
                    row = []
                    first = None
                    for j in range(-t % 3, t+(-t % 3)):
                        if not row or j % 3 == 0:
                            value = word()
                            ops += 1
                            if first is None:
                                first = value
                        row.append(extract(value, j % 3, 9)//8)
                        ops += 4
                    store(first & 255 if 0 < t < 3 else byte(), row)
                    ops += 10 if t else 5
                continue
            # Header and group handling, instruction counts from PAIR_STREAM.md.
            signed = tag < qbase
            require(tag < qbase+LIMITS[mode][1] and reps <= 64, "unsupported block")
            if signed:
                t, h = SPECIAL[tag-FIRST]
            else:
                t, h = tag-qbase+1, 0
                require(mode != "save8" or t > 4, "unused joined code")
            ops += 4+2+3+2+1+4
            if signed:
                ops += 3  # ADD midpoint, BIC mask, restore mask with ORR
            for _ in range(reps):
                for r in range(4):
                    row = []
                    ops += 1  # bias
                    for j in range(t):
                        slot = (r*t+j) % (4 if signed else 3)
                        if slot == 0:
                            value = word()
                            ops += 1
                        if signed:
                            offset = extract(value, slot, 8)
                            addr = 2048+offset if j >= t-h else 2048-offset
                        else:
                            addr = extract(value, slot, 9)
                        require(addr % 8 == 0 and 0 < addr <= 4088, "LDRD offset")
                        row.append(addr//8)
                        ops += 4
                    if upper and not signed and r == 3 and t % 3:
                        require(value & 0xfc0000 == 0, "address collision")
                        store((value >> 20)//16, row)
                        ops += 6
                    else:
                        store(byte(), row)
                        ops += 7  # sign extension, destination and output
                ops += 2  # four-row counter and back edge
    require(lo == hi and all(v is not None for v in out), "trailing bytes or missing row")
    return out, ops


def check():
    rng = Random(2026122807)
    for width, n in ((8, 4), (9, 3)):
        for slot in range(n):
            for j in range(1 << width):
                value = rng.getrandbits(32) & ~(((1 << width)-1) << (width*slot))
                value |= j << (width*slot)
                require(extract(value, slot, width) == j*8, "masked slot")
    # The short policy must agree with independent subset enumeration.
    count = 0
    for t in range(1, 5):
        for v in product((0, 1, 4, 8, 12, 20, 76), repeat=t+1):
            if not 0 < sum(v) <= 256:
                continue
            for mode, upper in product(("bank", "both"), (False, True)):
                fast = select(t, v, mode, upper)
                require(fast == select(t, v, mode, upper, True), "threshold versus all subsets")
                count += 1
    # Exercise all 14 byte bodies, the 64-block limit and the largest
    # signed offsets in the load instructions. Test stream syntax only.
    for t, h in SPECIAL:
        low = (1, 255, 3, 17)[:t-h]
        high = (511, 256, 260, 480)[:h]
        row = tuple(sorted(low+high))
        v = measure([row]*256, 383, "bank")
        require(v["bank"] == 256 and v["blocks"] == 64, "missing body")
    for t in range(1, 9):
        row = tuple(sorted(rng.sample(range(1, 512), t)))
        for mode in ("span8" if t > 4 else "quad", "join8"):
            v = measure([row]*256, 383, mode)
            require(v["quad"] == 256, "missing joined body")
    for row in ((511,), (1, 511)):
        # Position 255, with every high bit of the second term set.
        measure([row]*256, 383, "top")
    rows = [tuple(range(1, n+1)) for n in range(129)]
    rows += [(), (1,), (256,), (255, 511)]*75
    rows += [tuple(sorted(rng.sample(range(1, 512), rng.randint(0, 4)))) for _ in range(512)]
    for mode in MODES:
        measure(rows, 383, mode)
    for sample in (b"", b"\x01", bytes((255, 255, 1)), bytes((64, FIRST, 1)),
                   bytes((0, 172, 1)), bytes((0, 3, 1)), bytes((0, 0, 0, 1, 171, 1))):
        try:
            unpack(sample, 4, 383, "both")
        except ValueError:
            continue
        raise AssertionError("invalid stream accepted")
    print("verified", count, "policy comparisons, all 8/9-bit slots, 14 signed and 8 joined bodies")
    print("additional A32 bytes", {mode: code_bytes(mode) for mode in MODES})


def report(detail=False):
    totals = {name: [] for name in BANDS}
    for name, band, d, rows in fixtures():
        v = {mode: measure(rows, d, mode) for mode in MODES}
        totals[band].append(v)
        if detail:
            print(name, *(f"{k}={v[k]['ops']}/{v[k]['left']}" for k in MODES))
    require({k: len(v) for k, v in totals.items()} == BANDS, "cohorts")
    totals["all"] = sum(totals.values(), [])
    print("profile ops left signedRows joinedRows specialGroups ordinaryShortGroups")
    for group, items in totals.items():
        print(group, len(items))
        for mode in MODES:
            value = sum((v[mode] for v in items), Counter())
            cost = [v[mode]["ops"]-v["p3"]["ops"] for v in items]
            mem = [v[mode]["left"]-v["p3"]["left"] for v in items]
            print(mode, *(value[k] for k in ("ops", "left", "bank", "quad", "special", "check")),
                  "improved/both/worse", sum(d < 0 for d in cost),
                  sum(d < 0 and s < 0 for d, s in zip(cost, mem)), sum(d > 0 for d in cost),
                  "larger", sum(d > 0 for d in mem))
            if mode == "p3" and group in ("public", "all"):
                expected = (345403, 2581532, 653458) if group == "public" else (
                    1621812, 10142573, 2728781)
                require(tuple(value[k] for k in ("terms", "ops", "left")) == expected,
                        "P3 reference")
            if mode in ("join8", "save8") and group == "all":
                expected = (9829002, 2605547) if mode == "join8" else (9865131, 2518752)
                require((value["ops"], value["left"]) == expected, "reader regression")


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("--fixtures", action="store_true")
    cli.add_argument("--detail", action="store_true")
    args = cli.parse_args()
    check()
    if args.fixtures:
        report(args.detail)
