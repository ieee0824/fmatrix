"""Check the signed 9-bit windows using only Python's standard library.

The analytical counts below concern a proposed ARMv6 scan, not measured time.
Run directly for synthetic tests or pass --corpus to check saved .pmm1 products.
"""
import argparse
from collections import defaultdict
import csv
from hashlib import sha256
from itertools import permutations
from pathlib import Path
import random
from statistics import median
import struct


ROOT = Path(__file__).resolve().parents[1]
MASK = 0xff8
LANES = 0x0000ffff0000ffff


def require(condition, message):
    if not condition:
        raise ValueError(message)


def signed(x, k, free=False):
    """Pair adjacent transitions from the left, then visit terms from the right."""
    require(1 <= k <= 128 and 0 <= x < 1 << k, "input")
    d = x ^ (x >> 1)
    if free:
        d &= (1 << (k - 1)) - 1
    singles = ends = 0
    while d:
        b = d & -d
        d -= b
        if d & (b << 1):
            singles |= b << 1
            d -= b << 1
        else:
            ends |= b
    todo = singles | ends
    s = first = (x >> (k - 1)) if free else 0
    data = bytearray()
    while todo:
        j = todo.bit_length() - 1
        s ^= (ends >> j) & 1
        data.append(j | (s << 7))
        todo ^= 1 << j
    return first, data


def dynamic(x, k, free=False):
    """Independent binary-path optimum with right endpoint fixed or free."""
    a, b = 0, 0 if free else 1
    for i in range(k - 1, -1, -1):
        bit = (x >> i) & 1
        a, b = min(a, b + 1) + bit, min(a + 1, b) + 1 - bit
    return min(a, b)


def pack(rows, k, free=False):
    body, suffix = bytearray(), bytearray()
    for x in rows:
        initial, tokens = signed(x, k, free)
        q, r = divmod(len(tokens), 4)
        suffix.append(q | (r << 5) | (initial << 7))
        suffix.extend(tokens[:r])
        body.extend(tokens[r:])
    body.extend(reversed(suffix))
    return body


def first_offset(prev, word):
    # ORR word<<12,prev ; AND prev>>8,mask,prev
    merged = ((word << 12) | prev) & 0xffffffff
    return (merged >> 8) & MASK


def unpack(data, m, k, free=False):
    """No padding, no overread. Left and right cursors meet after the final row."""
    lo, hi = 0, len(data)
    for _ in range(m):
        require(hi > lo, "missing header")
        hi -= 1
        h = data[hi]
        a, r, q = h >> 7, (h >> 5) & 3, h & 31
        require((not a or free) and q * 4 + r <= (k + int(not free)) // 2, "bad header")
        require(hi - lo >= r + 4*q, "truncated payload")
        prev = h << 4 if free else h
        offsets = []
        for _ in range(r):
            hi -= 1
            prev = first_offset(prev, data[hi])
            offsets.append(prev)
        for _ in range(q):
            word, = struct.unpack_from("<I", data, lo)
            lo += 4
            offsets.extend((first_offset(prev, word), (word >> 4) & MASK,
                            (word >> 12) & MASK, (word >> 20) & MASK))
            prev = offsets[-1]
        if k < 128:
            require(all((v >> 4 & 127) < k for v in offsets), "column out of range")
        yield a, offsets
    require(lo == hi, "extra bytes")


def coefficients(initial, offsets, k):
    """Use formal columns to avoid agreement by coincidence for a sampled RHS."""
    out = [initial]*k
    state, last = initial, k
    for v in offsets:
        s, j, t = (v >> 3) & 1, (v >> 4) & 127, v >> 11
        require(0 <= v <= MASK and not v & 7 and j < last and s == state, "order or state")
        for i in range(0 if s != t else j, j + 1):
            out[i] += 1 - 2*s
        state, last = t, j
    require(all(a in (0, 1) for a in out), "nonbinary reconstruction")
    return sum(v << j for j, v in enumerate(out))


def lanes(values):
    return sum((x & 65535) << (16*i) for i, x in enumerate(values))


def add(x, y):
    return (((x & LANES) + (y & LANES)) & LANES |
            ((x & (LANES << 16)) + (y & (LANES << 16))) & (LANES << 16))


def rhs_table(b):
    prefix, table = [0]*4, [None]*512
    for j, row in enumerate(b):
        for h, x in enumerate(row):
            prefix[h] += x
        # Current state occupies bit 0 of the index. The next state is bit 8.
        table[2*j] = lanes(row)
        table[2*j+1] = lanes(-x for x in prefix)
        table[256+2*j] = lanes(prefix)
        table[256+2*j+1] = lanes(-x for x in row)
    return lanes(prefix), table


def products(data, m, b, free=False):
    total, table = rhs_table(b)
    for a, offsets in unpack(data, m, len(b), free):
        acc = total if a else 0
        for v in offsets:
            acc = add(acc, table[v >> 3])
        yield struct.unpack("<4h", acc.to_bytes(8, "little")), offsets


def check_windows():
    # All pairs of previous and new selectors. Exercise the high bits
    # discarded by a 32-bit shift and every alignment inside a word.
    for prev in range(0, 4096, 8):
        for b in range(256):
            want = (prev >> 11)*8 + 16*b
            require(first_offset(prev, b | 0xffffff00) == want, "carry")
            for pos in (1, 2, 3):
                word = (((prev >> 11) << 7) | (b << 8)) << (8*(pos-1))
                require(((word >> (8*pos - 4)) & MASK) == want, "inner offset")


def check_rows():
    rng = random.Random(202612280304)
    tests = 0
    for k in range(1, 129):
        mask = (1 << k)-1
        if k <= 16:
            xs = list(range(1 << k))
        else:
            xs = [0, mask, mask//3, mask ^ (mask//3)]
            xs += [rng.getrandbits(k) for _ in range(64)]
        if k == 128:
            # All 65 possible F values. In particular F=64 uses q=16.
            xs += [sum(1 << (2*i+1) for i in range(n)) for n in range(65)]
            xs += [mask ^ x for x in xs[-65:]]
        rng.shuffle(xs)
        b = [(-128, 127, rng.randrange(-128, 128), 127 if j & 1 else -128)
             for j in range(k)]
        for free in (False, True):
            data = pack(xs, k, free)
            size, observed = len(xs), set()
            for x, (output, offsets) in zip(xs, products(data, len(xs), b, free), strict=True):
                opt = dynamic(x, k, free)
                require(len(offsets) == opt, "minimum count")
                initial = x >> (k-1) if free else 0
                require(coefficients(initial, offsets, k) == x, "formal output")
                expected = tuple(sum(z for j, z in enumerate(col) if x >> j & 1) for col in zip(*b))
                require(output == expected, "four lanes")
                observed.add(opt)
                size += opt
                tests += 1
            require(len(data) == size, "payload size")
            if k == 128:
                require(observed == set(range(65)), "degree coverage")
    # The decoder is internal. Check length and pointer bounds separately.
    for data, m in [(b"", 1), (b"\x00\x00", 1), (b"\x01\x02\x03\x01", 1),
                    (b"\x00\x40", 1), (b"\x80", 1), (b"\x11", 1)]:
        try:
            list(unpack(data, m, 128))
        except ValueError:
            continue
        raise ValueError("accepted bad length or header")
    print("formal rows and four-lane products", tests)


def prices(p, n):
    q, r = divmod(p+n, 4)
    carry = int((p & 3) + (n & 3) >= 4)
    win = 14 + 20*q + 8*r
    pair = 19 + 6*(p+n) - p % 2 - n % 2
    four = 19 + 22*q + 7*r + 6*carry
    packed = 19 + 19*q + 7*r + 9*carry
    order = 15 + 9*(p+n) - (p+n) % 2
    return win, pair, four, packed, order


def check_prices():
    for f in range(65):
        for n in range(f+1):
            p = f-n
            win, pair, four, packed, order = prices(p, n)
            require(pair == 19 + sum(12*(v//2) + 5*(v%2) for v in (p, n)), "pair")
            require(four == 19 + sum(22*(v//4) + 7*(v%4) for v in (p, n)), "four")
            require(packed == 19 + sum(19*(v//4) + 7*(v%4) for v in (p, n)), "packed")
            require(pair-win >= (-2 if f < 4 else 2) and four-win >= 2, "saving")
            require(-13 <= packed-win <= 13, "packed gap")
            require(order-win == 1 + 16*(f//4) + 2*((f%4)//2), "order gap")


def digit(values):
    """Model ROR #8, USUB8, SEL from 0x08040201 or zero, USAD8 against zero."""
    require(len(set(values)) == len(values) == 4, "distinct selectors")
    word = int.from_bytes(bytes(values), "little")
    next_word = ((word << 24) & 0xffffffff) | (word >> 8)
    ge = [((word >> i) & 255) >= ((next_word >> i) & 255) for i in range(0,32,8)]
    return sum(b for b, flag in zip((1,2,4,8), ge) if flag) - 1


def check_menus():
    """Encode two independent list lengths in one header and a fixed number of orders."""
    order = {digit(v):v for v in permutations(range(4))}
    require(set(order) == set(range(14)), "cyclic patterns")
    rng = random.Random(202612280305)
    for limit, words, size in ((64, 1, 206), (128, 2, 234)):
        menu = [(f, base) for f in range(limit+1)
                for base in range(0, f+1, 1 if f+1 < 8*words else 14**words)]
        require(len(menu) == size <= 256, "length menu")
        codes = {key:id for id, key in enumerate(menu)}
        tried = 0
        for f in range(limit+1):
            for p in range(f+1):
                n = f-p
                major = p >= n
                pos, neg = rng.sample(range(256), p), rng.sample(range(256), n)
                first, second = (pos, neg) if major else (neg, pos)
                payload = first + second
                used = words if f+1 >= 8*words else 0
                d = p % (14**used)
                head = codes[f,p-d]
                for j in range(used):
                    start = 4*j
                    group = sorted(payload[start:start+4])
                    payload[start:start+4] = [group[i] for i in order[d % 14]]
                    d //= 14
                # Recover lengths and orientation with no per-row side data.
                length, count = menu[head]
                for j in range(words if length+1 >= 8*words else 0):
                    count += digit(payload[4*j:4*j+4]) * 14**j
                other = length - count
                if count >= other:
                    plus, minus = payload[:count], payload[count:]
                else:
                    minus, plus = payload[:other], payload[other:]
                require((count, other) == (p,n) and sorted(plus) == sorted(pos)
                        and sorted(minus) == sorted(neg), "length code")
                tried += 1
        print("length limit", limit, "headers", len(menu), "pairs", tried)


def corpus(suite):
    # The saved input and answer are verified against the repository manifest.
    root = ROOT / "results/row-order" / suite
    with (root/"cases.csv").open() as f:
        cases = list(csv.DictReader(f))
    traces = {}
    fixed = {}
    if suite == "turns":
        with (root/"arm/counts.csv").open() as f:
            traces = {(r["case"],r["method"]):int(r["insns"]) for r in csv.DictReader(f)
                      if r["phase"] == "full" and r["method"] in ("signed", "order")}
        require(len(traces) == 2*len(cases), "trace count")
    octets = {bytes((i >> j) & 1 for j in range(8)):i for i in range(256)}
    groups = defaultdict(list)
    rows = terms = 0
    for r in cases:
        m = int(r["m"])
        buf = (ROOT / "build/row-groups-inputs" / (r["case"]+".pmm1")).read_bytes()
        pos = 64 + 128*m
        a, raw, expected = buf[64:pos], buf[pos:pos+512], buf[pos+512:pos+512+16*m]
        require(sha256(a+raw).hexdigest() == r["inputs"], "input digest")
        require(sha256(expected).hexdigest() == r["answer"], "answer digest")
        xs = [int.from_bytes(bytes(octets[a[j:j+8]] for j in range(i,i+128,8)), "little")
              for i in range(0,len(a),128)]
        data = pack(xs, 128)
        b = list(struct.iter_unpack("4b", raw))
        totals = [0]*5
        for (y, v), target in zip(products(data, m, b), struct.iter_unpack("<4i", expected), strict=True):
            require(y == target, "corpus product")
            n = sum((item >> 3) & 1 for item in v)
            for i, cost in enumerate(prices(len(v)-n, n)):
                totals[i] += cost
            terms += len(v)
            rows += 1
        if suite == "turns":
            require(len(data) == m + int(r["signed"]), "payload and minimum length")
            for key, cost in (("signed", totals[1]), ("order", totals[4])):
                diff = traces[r["case"],key] - cost
                require(fixed.setdefault(key, diff) == diff > 0, "trace and scan price")
        for key in (r["band"], "all"):
            groups[key].append(totals)
    print(suite, "rows", rows, "terms", terms, "packed bytes", rows+terms)
    if fixed:
        print("fixed costs for existing scans", fixed)
    print("band cases 2-way 4-way packed4 order (reference/window median, window lower/equal/higher)")
    for key, records in groups.items():
        summary = []
        for i in range(1, 5):
            ratios = [v[i]/v[0] for v in records]
            lower, equal = sum(x>1 for x in ratios), sum(x==1 for x in ratios)
            summary.append(f"{median(ratios):.4f} ({lower}/{equal}/{len(ratios)-lower-equal})")
        print(key, len(records), *summary)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--corpus", choices=("alternating", "turns"))
    opts = parser.parse_args()
    check_windows()
    check_prices()
    check_menus()
    check_rows()
    if opts.corpus:
        corpus(opts.corpus)
