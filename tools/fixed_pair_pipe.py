"""Check centered short dictionary layouts and compare A32 work, without timing."""
from argparse import ArgumentParser
from csv import DictReader
from hashlib import sha256
from pathlib import Path
from random import Random
from statistics import median

ROOT = Path(__file__).resolve().parents[1]
RESULTS = ROOT/"results/row-order"
INPUT = ROOT/"build/row-groups-inputs"
ALL = (1 << 128)-1
EVEN = ALL//3
W = (1 << 32)-1
TRIPLES = ((1 << 72)-1)//7
PAIRS = (((1 << 56)-1)//3) << 72
STEPS = tuple((w, ALL//((1 << (2*w))-1)) for w in (1, 2, 4, 8, 16, 32, 64))
BUILD = {"neighbor":383, "tree":382, "subset":324, "octet":336}
MAXIMUM = {"neighbor":64, "tree":64, "subset":52, "octet":52}
BLOCK3 = sum(9 << j for j in range(0, 96, 8))
BLOCK2 = sum(64 << j for j in range(0, 96, 8)) | (((1 << 32)-1)//3 << 96)


def second_bits(x):
    # Each carry clears one even-start run through its end, with the
    # first zero stopping it. Intersect with x to drop the stopping bit.
    starts = x & ~(x << 1)
    return x & ((x+(starts & EVEN)) ^ (ALL ^ EVEN))


def second_words(x):
    result = prev = carry = 0
    for pos in range(0, 128, 32):
        a = (x >> pos) & W
        starts = a & ~((a << 1) | prev) & 0x55555555
        total = a+starts+carry
        result |= (a & (total ^ 0xaaaaaaaa)) << pos
        prev, carry = a >> 31, total >> 32
    return result


def counts(x):
    n = x.bit_count()
    adj = n-second_bits(x).bit_count()
    two, three = x | (x >> 1), x | (x >> 1) | (x >> 2)
    subset = (three & TRIPLES).bit_count()+(two & PAIRS).bit_count()
    octet = (three & BLOCK3).bit_count()+(two & BLOCK2).bit_count()
    for w, starts in STEPS:
        x &= (x >> w) & starts
        n -= x.bit_count()
        if not x:
            break
    return adj, n, subset, octet


def dictionary(name):
    # Slot 0 is the row bias. Masks stand for signed leaves, where each
    # leaf is negated if its column belongs to the reference row.
    d = [0]+[1 << j for j in range(128)]
    if name == "neighbor":
        d += [3 << j for j in range(127)]
    elif name == "tree":
        for j in range(1, 255, 2):
            d.append(d[j]+d[j+1])
    else:
        two, three = (PAIRS, TRIPLES) if name == "subset" else (BLOCK2, BLOCK3)
        for j in range(128):
            if three >> j & 1:
                d.extend(x << j for x in (5, 6, 7, 3))  # AC, BC, ABC, AB
            if two >> j & 1:
                d.append(3 << j)
    assert len(d) == len(set(d)) == (253 if MAXIMUM[name] == 52 else 256)
    return d


def greedy(x, d, name):
    # Independent scalar cover. Neighbor pairs are taken from the left.
    ids = []
    if name == "neighbor":
        while x:
            j = (x & -x).bit_length()-1
            pos = 1+j+128*int(x >> (j+1) & 1)
            ids.append(pos)
            x ^= d[pos]
    else:
        for i in sorted(range(1, len(d)), key=lambda i: -d[i].bit_count()):
            if x & d[i] == d[i]:
                ids.append(i)
                x ^= d[i]
    assert not x
    return bytes(ids)


def meet(rows):
    # Each odd tail remains with the count. Each pair occupies a separate
    # aligned halfword taken backwards, so the cursors meet on the last row.
    head, pairs = bytearray(), bytearray()
    for row in rows:
        head.append(len(row))
        if len(row) & 1:
            head.append(row[-1])
        for j in range(0, len(row)-1, 2):
            pairs.extend((row[j+1], row[j]))
    i = len(head) & 1
    data = bytes(i)+head+pairs[::-1]
    end = len(data)
    assert end % 2 == 0 and end == i+len(rows)+sum(map(len, rows))
    decoded = []
    while i != end:
        assert i < end
        n = data[i]
        i += 1
        r = bytearray()
        remaining = n-2
        if remaining >= 0:
            end -= 2
            word = data[end] | (data[end+1] << 8)
        while remaining >= 0:
            first, second = ((word << 3) & 2040)//8, ((word >> 5) & 2040)//8
            remaining -= 2
            if remaining >= 0:
                end -= 2
                word = data[end] | (data[end+1] << 8)
            r.extend((first, second))
        if remaining & 1:
            r.append(data[i])
            i += 1
        decoded.append(bytes(r))
    assert decoded == rows


def offsets(row):
    data = [8*j for j in row]
    out, p = [], 0
    remaining = len(row)-2
    if remaining >= 0:
        r11, r4 = data[:2]
        p = 2
    while remaining >= 0:
        r6 = r4//8
        r4 = r11//8
        remaining -= 2
        if remaining >= 0:
            r11 = data[p]
            p += 1
        out.append(r4)
        if remaining >= 0:
            r4 = data[p]
            p += 1
        out.append(r6)
    if remaining & 1:
        out.append(data[p]//8)
        p += 1
    assert p == len(row) and bytes(out) == row


def binary(row):
    combined = 0
    for j in range(0, len(row), 4):
        combined |= int.from_bytes(row[j:j+4], "little")
    return not (combined & 0xfefefefe)


def check():
    rng = Random(2026122803)
    for k in range(1, 17):
        for x in range(1 << k):
            mask, y = 0, x
            while y:
                first = y & -y
                mask |= y & (first << 1)
                y &= ~(first | (first << 1))
            assert mask == second_words(x) == second_bits(x)
    assert counts(ALL) == (64, 1, 52, 52)
    assert counts(EVEN)[:2] == (64, 64)
    # Exercise 0..128 lengths including odd rows and all selector limits.
    for n in range(129):
        sample = bytes(1+(j*23)%255 for j in range(n))
        meet([sample])
        meet([b"", sample, b"\xff", b"", sample[::-1]])
        offsets(sample)
    for j in range(128):
        for bit in range(1, 8):
            row = bytearray([1])*128
            row[j] |= 1 << bit
            assert not binary(row)
    for n in (3, 7, 128):
        for j in range(n+1):
            lanes = [j,n-j,n//2,n]
            total = sum(x << (8*i) for i, x in enumerate(lanes))
            if n == 128:
                total += 0x3f3f3f3f
            mask = (total >> {3:1,7:2,128:7}[n]) & 0x01010101
            assert mask == sum((2*x>n) << (8*i) for i,x in enumerate(lanes))
    inputs = [0, ALL, EVEN, ALL ^ EVEN]+[rng.getrandbits(128) for _ in range(256)]
    inputs += [((1 << (j-i))-1) << i for j in (32, 33, 64, 65, 96, 97, 128) for i in range(j)]
    right = [(-128, 127, j-64, rng.randrange(-128, 128)) for j in range(128)]
    ref = rng.getrandbits(128)
    base = [sum(v for j, v in enumerate(col) if ref >> j & 1) for col in zip(*right)]
    for mode, name in enumerate(BUILD):
        d = dictionary(name)
        encoded = []
        table = [[sum((-v if ref >> j & 1 else v) for j, v in enumerate(col) if mask >> j & 1)
                  for col in zip(*right)] for mask in d]
        for x in inputs:
            assert second_words(x) == second_bits(x)
            ids = greedy(x, d, name)
            assert len(ids) == counts(x)[mode] <= MAXIMUM[name]
            encoded.append(ids)
            value = [base[j]+sum(table[i][j] for i in ids) for j in range(4)]
            assert value == [sum(v for j, v in enumerate(col) if (x ^ ref) >> j & 1)
                             for col in zip(*right)]
        meet(encoded)
    print("verified 131070 small runs, 129 lengths and", len(inputs), "centered rows per dictionary")


def load(path):
    with (RESULTS/path).open() as src:
        return list(DictReader(src))


def scans(m, terms, odd):
    pairs = (terms-odd)//2
    assert 0 <= odd <= m and terms == 2*pairs+odd
    return (13*m+12*pairs+5*odd, 13*m+11*pairs+5*odd, 13*m+10*pairs+4*odd)


def evidence():
    rows = load("bias/cases.csv")
    assert len(rows) == 42
    recipes = {r["case"]:r for r in load("arbor/plans.csv") if r["method"] == "center"}
    price = {(r["case"],r["method"],r["phase"]):int(r["insns"]) for r in load("bias/arm/counts.csv")}
    for row in rows:
        key = row["case"]
        plan = recipes[key]
        d, t = int(plan["pairs"]), int(plan["terms"])
        assert 2*int(row["loops"])+int(row["tail"]) == t
        scan = scans(int(row["m"]), t, int(row["tail"]))[0]
        fixed = 1607+14*d if d else 1586
        assert price[key, "early", "full"] == price[key, "control", "full"] == scan+fixed
    print("matched the fixed and per-row cost of 42 existing bias products")
    return rows, price


def fixtures(rows, price):
    pack = {bytes(i >> j & 1 for j in range(8)):i for i in range(256)}
    samples = []
    changes = {}
    for row in rows:
        key, m = row["case"], int(row["m"])
        body = (INPUT/(key+".pmm1")).read_bytes()
        data = body[64:64+128*m]
        assert max(data) <= 1 and sha256(body[64:64+128*m+512]).hexdigest() == row["inputs"]
        center = sum((2*data[j::128].count(1) > m) << j for j in range(128))
        packed = bytes(pack[data[j:j+8]] for j in range(0, len(data), 8))
        words = [int.from_bytes(packed[j:j+16], "little") for j in range(0, len(packed), 16)]
        for flip, ref in (("zero", 0), ("major", center)):
            values = [counts(x ^ ref) for x in words]
            for mode, name in enumerate(BUILD):
                t = sum(v[mode] for v in values)
                odd = sum(v[mode] & 1 for v in values)
                assert max(v[mode] for v in values) <= MAXIMUM[name]
                scores = scans(m, t, odd)
                # Hold common costs fixed. Replace only the 14*d body.
                model = 1607+BUILD[name]+scores[1]
                samples.append((row["band"], key, flip, name, model, t, odd))
                original = 1607+14*(124 if MAXIMUM[name] == 52 else 127)+scores[0]
                for rival in ("early", "word-rot"):
                    bound = price[key,rival,"full"]
                    for label, v in (("right",1607+BUILD[name]+scores[0]),
                                     ("pair",model), ("offset",1607+BUILD[name]+scores[2])):
                        if v < bound <= original:
                            changes.setdefault((flip,name,rival,label),[]).append(key)
    for tag in ("public", "all"):
        for flip in ("zero", "major"):
            for name in BUILD:
                s = [(key, model, t, odd) for band,key,f,n,model,t,odd in samples
                     if (tag == "all" or tag == band) and f == flip and n == name]
                assert len(s) == (42 if tag == "all" else 14)
                for rival in ("early", "word-rot"):
                    ratios = [price[k,rival,"full"]/v for k,v,_,_ in s]
                    # Left conversion may consume at most this many instructions
                    # to equal the reference for the chosen number of products.
                    limits = [median(price[k,rival,"setup"]+uses*(price[k,rival,"full"]-v)
                                     for k,v,_,_ in s) for uses in (1, 16, 128)]
                    print(tag, flip, name, rival, sum(t for _,_,t,_ in s), sum(o for _,_,_,o in s),
                          round(median(ratios), 4), sum(r > 1 for r in ratios), *limits)
    for label, keys in sorted(changes.items()):
        print("crossed", *label, *keys)


if __name__ == "__main__":
    if not __debug__:
        raise SystemExit("enable assertions")
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--fixtures", action="store_true")
    args = cli.parse_args()
    check()
    rows, price = evidence()
    if args.fixtures:
        fixtures(rows, price)
