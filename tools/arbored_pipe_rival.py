"""Static model for an additive centered recipe. No timers, firmware or writes."""
from argparse import ArgumentParser
from collections import Counter
from csv import DictReader
from hashlib import sha256
from pathlib import Path
from random import Random
from re import finditer
from statistics import median
from struct import iter_unpack


ROOT = Path(__file__).resolve().parents[1]
RAW = ROOT/"build/row-groups-inputs"
BOOK = ROOT/"results/row-order"
W = (1 << 32)-1
SCRATCH = 256*4+32*4+32*128


def read(name):
    with (BOOK/name).open() as f:
        return list(DictReader(f))


def swap(a, b):
    t = (a ^ (b << 8)) & 0xff00ff00
    return a ^ t, b ^ (t >> 8)


def half(a, b):
    # PKHBT a,b,LSL#16 and PKHTB b,a,ASR#16
    return (a & 65535) | ((b << 16) & W), (b & 0xffff0000) | (a >> 16)


def pop32(x):
    # Sum the eight-bit counts with USADA8 against zero in the A32 model.
    x -= (x >> 1) & 0x55555555
    x = (x & 0x33333333)+((x >> 2) & 0x33333333)
    x = ((x+(x >> 4)) & W) & 0x0f0f0f0f
    return sum(x.to_bytes(4, "little"))


def four(raw):
    """32 adjacent samples of 4 bytes. Real input uses a 128-byte stride."""
    check = 0
    t = [0]*4
    for j, (v,) in enumerate(iter_unpack("<I", raw)):
        check |= v
        t[j//8] |= (v << (j % 8)) & W
    if check & 0xfefefefe:
        raise ValueError("invalid input")
    x0, x1 = swap(t[0], t[1])
    x2, x3 = swap(t[2], t[3])
    a, c = half(x0, x2)
    b, d = half(x1, x3)
    return a, b, c, d


def emit(masks, n):
    # Scratch cursor number 31-i points to row i because CLZ counts from
    # the top, whereas the original row numbers start at the bottom.
    cursor = [bytearray() for _ in range(32)]
    for index, word in enumerate(masks):
        while word:
            i = 32-word.bit_length()
            word &= ~(0x80000000 >> i)
            cursor[i].append(index)
    assert all(not x for x in cursor[:32-n])
    return list(reversed(cursor))[:n]


def stream(lists, header):
    p = (len(header)+3)&~3
    q = p+len(lists)+sum(map(len, lists))
    buf = bytearray(q)
    buf[:len(header)] = header
    for codes in lists:
        n = len(codes)
        assert n <= 128 and p+n < q
        q -= 1
        buf[q] = n
        cut = n & ~3
        buf[p:p+cut] = codes[:cut]
        p += cut
        for x in codes[cut:]:
            q -= 1
            buf[q] = x
    assert p == q
    p = (len(header)+3)&~3
    q = len(buf)
    decoded = []
    for _ in lists:
        q -= 1
        c = buf[q]-4
        row = bytearray()
        while c >= 0:
            assert p % 4 == 0 and p+4 <= q
            row.extend(buf[p:p+4])
            p += 4
            c -= 4
        for _ in range(c+4):
            assert q > p
            q -= 1
            row.append(buf[q])
        decoded.append(row)
    assert p == q and decoded == lists
    return buf


def apply(planes, edges, block_bits):
    """Use a bit per row or one bit per byte. Keep only positive terms."""
    work = planes.copy()
    a = b = 0
    for v in work:
        b ^= a & v
        a ^= v
    savings = touched = 0
    for x, y in edges:
        assert 0 <= x < y < len(work)
        v = work[x] & work[y]
        if block_bits:
            assert v.bit_count() > 10  # admission rule for the training input
        savings += v.bit_count()
        # A nonzero bit anywhere in a 32-row block makes one active merge.
        seen = v
        for shift in (8, 16, 32, 64, 128):
            seen |= seen >> shift
        touched += (seen & block_bits).bit_count()
        work[x] ^= v
        work[y] ^= v
        work.append(v)
        b ^= ~a & v
        a ^= v
    assert len(work) <= 255
    # Reverse every accepted merge. At each step no row can need both a
    # term and its parent. This also proves all numeric products agree.
    old = work.copy()
    for x, y in reversed(edges):
        v = old.pop()
        assert v & (old[x] | old[y]) == 0
        old[x] |= v
        old[y] |= v
    assert old == planes
    return work, savings, touched, a, b


def check():
    rng = Random(2026122811)
    for i in range(128):
        example = bytearray(128)
        example[i] = 1
        assert four(example) == tuple((1 << (i//4)) if u == i%4 else 0 for u in range(4))
        for bit in range(1, 8):
            example[i] = 1 | (1 << bit)
            try:
                four(example)
            except ValueError:
                continue
            raise ValueError("missed invalid bit")
    for n in range(1, 33):
        values = [rng.getrandbits(128) for _ in range(n)]
        values[0] = (1 << 128)-1
        flip = rng.getrandbits(128)
        rows = [bytes(x >> j & 1 for j in range(128)) for x in values]+[bytes(128)]*(32-n)
        planes = []
        live = (1 << n)-1
        for j in range(0, 128, 4):
            masks = four(b"".join(row[j:j+4] for row in rows))
            planes.extend((v ^ (W if flip >> (j+u) & 1 else 0)) & live for u, v in enumerate(masks))
        edges = [tuple(sorted(rng.sample(range(128+j), 2))) for j in range(127)]
        masks, _, _, a, b = apply(planes, edges, 0)
        lists = emit(masks, n)
        assert sum(pop32(x) for x in masks) == sum(map(len, lists))
        for i, x in enumerate(values):
            ids = {j for j in range(128) if (x ^ flip) >> j & 1}
            for index, (p, q) in enumerate(edges, 128):
                if p in ids and q in ids:
                    ids.remove(p)
                    ids.remove(q)
                    ids.add(index)
            assert list(lists[i]) == sorted(ids)
            assert (a >> i & 1)+2*(b >> i & 1) == len(ids)%4
        stream(lists, bytes(17+2*len(edges)))
    for d in (0, 1, 126, 127):
        for extra in range(4):
            stream([bytearray((7*j) % 255 for j in range(t)) for t in range(129)]
                   + [bytearray()] * extra, bytes(17+2*d))
    assert pop32(W) == 32 and pop32(0) == 0
    print("checked 128 positions, 896 invalid bits, all block lengths and 0..128 selectors")


def preparation(m, d, t, q, r, h):
    """Count only the explicit A32 bodies in the note."""
    blocks, tail = (m+31)//32, m % 32
    transpose = 3728*blocks
    if tail:
        transpose += 8+10*tail+6*(32-tail)+128
    joins = 9*d*blocks+4*h
    # Four planes per iteration, up to three unused entries zeroed per block.
    groups = (128+d+3)//4
    scatter = (64+15*groups+4*groups-128-d)*blocks+6*t
    layout = 14*m+4*q+4*r
    core = transpose+joins+scatter+layout
    count_pass = transpose+joins+(35*groups+4*groups-128-d)*blocks
    return core, core+4*(m+r)+4*q, core+count_pass


def content(row, raw, plan, digest):
    m = int(row["m"])
    body = (RAW/(row["case"]+".pmm1")).read_bytes()
    left = body[64:64+128*m]
    end = 64+128*m+512
    assert sha256(body[64:end]).hexdigest() == row["inputs"] and max(left) <= 1
    assert sha256(body[end:end+16*m]).hexdigest() == row["answer"]
    assert len(raw) == 1088 and sha256(raw).hexdigest() == row["recipe_sha"]
    center = raw[544:816]
    d = center[0]
    assert center[1] == 0 and d == int(plan["pairs"])
    flip = int.from_bytes(center[2:18], "little")
    edges = list(zip(center[18:18+2*d:2], center[19:18+2*d:2]))
    # Vectorize all blocks with Python integers. Each lane has eight
    # bits. Its sum is at most 128, so no carry can reach an adjacent row.
    columns = [int.from_bytes(left[j::128], "little") for j in range(128)]
    assert flip == sum((2*x.bit_count() > m) << j for j,x in enumerate(columns))
    for start in {0, (m-1)//32*32}:
        n = min(m-start, 32)
        tile = left[start*128:(start+n)*128]+bytes((32-n)*128)
        for j in range(0, 128, 4):
            actual = four(b"".join(tile[i:i+4] for i in range(j, len(tile), 128)))
            expected = tuple(sum(tile[128*i+j+u] << i for i in range(n)) for u in range(4))
            assert actual == expected
    ones = ((1 << (8*m))-1)//255
    masks = [x ^ (ones if flip >> j & 1 else 0) for j,x in enumerate(columns)]
    block_bits = ((1 << (256*((m+31)//32)))-1)//((1 << 256)-1)
    out, savings, h, a, b = apply(masks, edges, block_bits)
    lengths = sum(out).to_bytes(m, "little")
    t, odd = sum(lengths), a.bit_count()
    r = odd+2*b.bit_count()
    q = (t-r)//4
    assert max(lengths) <= 128 and t == int(plan["terms"]) == sum(x.bit_count() for x in masks)-savings
    assert t <= 64*m-11*d and 0 <= h <= d*((m+31)//32)
    assert t == 2*int(row["loops"])+odd and odd == int(row["tail"])
    assert q == sum(v//4 for v in lengths) and r == sum(v%4 for v in lengths)
    assert (a | b).bit_count() == sum(v%4 != 0 for v in lengths)
    # Match the recorded byte stream, not just its item counts. The
    # finditer step enumerates set rows in a full column by byte offset.
    lists = [bytearray() for _ in range(m)]
    for index, word in enumerate(out):
        for bit in finditer(b"\x01", word.to_bytes(m, "little")):
            lists[bit.start()].append(index)
    header = center[:1]+center[18:18+2*d]+center[2:18]
    assert sha256(stream(lists, header)).hexdigest() == digest
    return m, d, t, q, r, h


def crossover(s, p, a, b):
    """First positive integer R with s+R*p < a+R*b for this and all larger R."""
    if p == b and s < a:
        return 1
    if p >= b:
        return None
    return max(1, 1+(s-a)//(b-p))


def evidence():
    rows = read("bias/cases.csv")
    plans = {r["case"]:r for r in read("arbor/plans.csv") if r["method"] == "center"}
    recipes = read("arbor/recipes.csv")
    assert len(rows) == len(plans) == len(recipes) == 42
    def price(name):
        return {(r["case"],r["method"],r["phase"]):int(r["insns"]) for r in read(name+"/arm/counts.csv")}
    bias, quads = price("bias"), price("quads")
    jump = {r["case"]:r for r in read("quads/plans.csv") if r["method"] == "jump"}
    assert len(jump) == len(rows)
    data = []
    for row, recipe in zip(rows, recipes, strict=True):
        case = row["case"]
        assert case == recipe["case"]
        m,d,t,q,r,h = content(row,bytes.fromhex(recipe["hex"]),plans[case],jump[case]["sha256"])
        fixed = 1607+14*d if d else 1586
        early = fixed+13*m+6*t-int(row["tail"])
        assert early == bias[case,"early","full"] == quads[case,"early","full"]
        for method in ("early","word-rot"):
            assert quads[case,method,"setup"] == bias[case,method,"setup"]+43
            assert quads[case,method,"full"] == bias[case,method,"full"]
        size = ((17+2*d+3)&~3)+m+t
        assert (t,q,r,size) == tuple(int(jump[case][k]) for k in ("terms","groups","tails","left_B"))
        p = (1655+14*d if d else 1636)+13*m+19*q+5*r
        assert p == quads[case,"jump","full"]
        assert p+2*r == quads[case,"hide","full"] == quads[case,"plain","full"]
        fast, staged, twice = preparation(m,d,t,q,r,h)
        band = row["band"]
        if band.startswith("piece"):
            band = "piece"
        elif band not in ("public","columns"):
            band = "rest"
        measures = {name:(quads[case,name,"setup"], quads[case,name,"full"])
                    for name in ("early","choose","word-rot","jump")}
        data.append(dict(case=case,band=band,refs=measures,m=m,t=t,q=q,r=r,h=h,
                         size=size, reserve=65*m-11*d+3,
                         direct=fast, staged=staged, twice=twice, full=p, tail7=p+2*r, right=8*(129+d)))
    assert Counter(x["band"] for x in data) == dict(public=14,columns=7,piece=12,rest=9)
    return data


def report(data):
    for band in ("public","columns","piece","rest","all"):
        sample = [x for x in data if band in ("all", x["band"])]
        totals = {k:sum(x[k] for x in sample)
                  for k in ("m","t","q","r","h","size","right","reserve","direct","staged","twice","full","tail7")}
        print(band, totals, "workspace", SCRATCH)
        for name in ("early","choose","word-rot","jump"):
            refs = [x["refs"][name] for x in sample]
            print(name, "setup,product", sum(s for s,p in refs), sum(p for s,p in refs))
            for mode in ("direct","staged","twice"):
                limits = [crossover(x[mode],x["full"],a,b) for x,(a,b) in zip(sample,refs)]
                def gains(n):
                    slack = [a-x[mode]+n*(b-x["full"]) for x,(a,b) in zip(sample,refs)]
                    return sum(v > 0 for v in slack), median(slack)
                first = [n for n in limits if n is not None]
                print(mode, "wins,slack for 1,16,128", *(gains(n) for n in (1,16,128)),
                      "finite,median",len(first), median(first) if first else "-")


if __name__ == "__main__":
    if not __debug__:
        raise SystemExit("enable assertions")
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--fixtures", action="store_true")
    args = cli.parse_args()
    check()
    if args.fixtures:
        report(evidence())
