"""R19 signed IDs and dense exceptions. Price and verify the exact A32 stream.

The optional development check only reads the 26 R16 book panels. No timings.
"""
from argparse import ArgumentParser
from collections import Counter, defaultdict
from csv import DictReader
from functools import lru_cache
from hashlib import sha256
import os
from pathlib import Path
import re
from struct import iter_unpack, pack, unpack_from
from subprocess import check_output

from armprobe.report import require
from four512_words import linked_words, target
from trit_block_sparse import BOOK, ROOT, Case, saved


SOURCE = ROOT/"internal/indexpanel/trit_escape_arm.s"
METHODS = ("escape", "escaperef")


@lru_cache(maxsize=1)
def records():
    with (BOOK/"plans.csv").open(newline="") as f:
        plans = {p["case"]: p for p in DictReader(f) if p["method"] == "ref2"}
    with (BOOK/"cases.csv").open(newline="") as f:
        cases = {p["case"]: p for p in DictReader(f)}
    require(len(cases) == 26 and cases.keys() == plans.keys(), "development inputs")
    return cases, plans


def hints_for(c):
    name = c.name.replace("trit-", "book-", 1) if c.name.startswith("trit-") else c.name
    cases, plans = records()
    require(name in plans and Path(name).name == name, "unknown panel")
    p = plans[name]
    require(int(cases[name]["m"]) == c.m and int(p["updates"]) == 0, "R16 panel")
    data = (ROOT/"build/row-groups-inputs"/(name+".pmm1")).read_bytes()
    require(sha256(data).hexdigest() == cases[name]["frame"], "frame")
    pos = 576 + 128*c.m + ((16*c.m+31) & ~31) + int(p["offset"])
    hint = data[pos:pos+int(p["hints_B"])]
    require(len(hint) == 2*c.m and sha256(hint).hexdigest() == p["hint_sha"], "hints")
    return hint


def encode(rows, hints=b""):
    """Build separate streams; Go writes both ends of one sized slice."""
    require(1 <= len(rows) <= 4096 and len(hints) in (0, 2*len(rows)), "dimensions")
    low, high = bytearray(), bytearray()
    for i, row in enumerate(rows):
        require(len(row) == 128 and set(row) <= {-1, 0, 1}, "trit")
        d = unpack_from("<H", hints, 2*i)[0] if hints else 0
        require(d <= min(i, 256), "parent")
        v = row
        n = sum(map(abs, row))
        if d:
            diff = tuple(x-y for x, y in zip(row, rows[i-d]))
            t = sum(map(abs, diff))
            if t <= min(30, n-1):
                v, n = diff, t
            else:
                d = 0
        if n > 31:
            bitset = sum(1 << (255-2*j-(x < 0)) for j, x in enumerate(row) if x)
            high.extend((bitset >> 224).to_bytes(4, "big"))
            for k in range(6, -1, -1):
                low.extend(pack("<I", (bitset >> (32*k)) & 0xffffffff))
        else:
            if d:
                high.extend((255-n if n else 224, d-1))
            else:
                high.append(223-n)
            for j, x in enumerate(v):
                high.extend([2*j+(x < 0)]*abs(x))
    return bytes(low + high[::-1])


def unpack(data, m):
    """Reject gaps, overlaps and noncanonical IDs without assuming zero padding."""
    lo, hi = 0, len(data)

    def take(n):
        nonlocal hi
        require(hi-lo >= n, "short high stream")
        hi -= n
        return data[hi:hi+n][::-1]

    for i in range(m):
        before = hi-lo
        tag = take(1)[0]
        dense = tag < 192
        d, ids = 0, []
        if dense:
            masks = [int.from_bytes(bytes([tag])+take(3), "big")]
            require(hi-lo >= 28 and lo % 4 == 0, "short low stream")
            masks.extend(unpack_from("<7I", data, lo))
            lo += 28
            for g, word in enumerate(masks):
                require(not (word & (word >> 1) & 0x55555555), "conflicting signs")
                while word:
                    j = 32-word.bit_length()
                    ids.append(32*g+j)
                    word ^= 1 << (31-j)
            require(len(ids) > 31, "unnecessary exception")
        else:
            require(tag != 255, "reserved marker")
            if tag < 224:
                t = 223-tag
            else:
                d = take(1)[0]+1
                require(d <= i, "reference before start")
                t = 0 if tag == 224 else 255-tag
            ids = take(t)
            require(all(x < y and x//2 != y//2 or d and x == y
                        for x, y in zip(ids, ids[1:])), "ID order")
        n = before-(hi-lo)
        require(n <= 32 and n == (32 if dense else 1+len(ids)+bool(d)), "record size")
        yield d, ids, dense, n
    require(hi == lo, "trailing bytes")


def row_cost(t, d, dense):
    if dense:
        return 54+7*t
    if d and t == 0:
        return 10
    return (19 if d else 16)+5*t


def audit(c, data):
    """Decode actual bytes. Compare every coefficient and four result lanes."""
    w = [tuple(sign*x for x in r) for r in c.b for sign in (1, -1)]
    output, prev = [], []
    terms = dense = refs = copies = peak = 0
    scan = 5
    for i, (d, ids, is_dense, size) in enumerate(unpack(data, c.m)):
        acc = list(output[i-d]) if d else [0]*4
        row = list(prev[i-d]) if d else [0]*128
        for key in ids:
            j = key//2
            row[j] += 1-2*(key & 1)
            require(abs(row[j]) <= 1, "partial coefficient")
            for k, v in enumerate(w[key]):
                acc[k] += v
                require(abs(acc[k]) <= 16384, "halfword overflow")
        require(tuple(row) == c.rows[i] and tuple(acc) == c.expected[i], "R19 decode")
        require(not d or len(ids) < sum(map(abs, row)), "unhelpful reference")
        output.append(acc)
        prev.append(row)
        terms += len(ids)
        scan += row_cost(len(ids), d, is_dense)
        dense += is_dense
        peak = max(peak, size)
        refs += bool(d)
        copies += bool(d) and not ids
    return dict(left=len(data), table=2048, terms=terms, scan=scan, right=616,
                total=scan+616, passes=1, peak=peak, refs=refs, copies=copies,
                dense=dense, read=16*refs, write=16*c.m, left_read=len(data),
                table_read=8*terms, table_write=2048, right_read=512)


def evaluate(c, hints):
    for name, h in zip(METHODS, (b"", hints)):
        data = encode(c.rows, h)
        yield name, data, audit(c, data)


def compare(c):
    return {key: cost for key, _, cost in evaluate(c, hints_for(c))}


def assemble():
    goroot = Path(check_output(["go", "env", "GOROOT"], text=True).strip())
    listing = check_output(["go", "tool", "asm", "-p", "fmatrix/internal/indexpanel",
                            "-I", str(goroot/"pkg/include"), "-S", "-o", os.devnull,
                            str(SOURCE)], text=True,
                           env=dict(os.environ, GOOS="linux", GOARCH="arm", GOARM="6"))
    raw = bytearray()
    for line in listing.splitlines():
        match = re.match(r"^\s*0x([0-9a-f]+) ((?:[0-9a-f]{2} ){4,16})", line)
        if match:
            require(int(match[1], 16) == len(raw), "listing gap")
            raw.extend(bytes.fromhex(match[2]))
    return 0, tuple(v for v, in iter_unpack("<I", raw))


def check(words):
    """Check all A32 words, branches, access widths and instruction counts."""
    p = 0

    def take(*expected):
        nonlocal p
        require(words[p:p+len(expected)] == expected, f"machine words at {4*p:#x}")
        p += len(expected)

    def jump(op):
        nonlocal p
        dest = target(words, p, op)
        require(0 <= dest < len(words), "branch leaves reader")
        p += 1
        return dest

    take(0xe52de008, 0xe28d500c, 0xe895001f, 0xe0833001)
    row = p
    take(0xe5735001, 0xe25550e0)                      # LDRB predec, SUBS #224
    parent = jump(0x2a)
    parent_header = p-row
    take(0xe2955020)
    dense = jump(0x3a)
    dense_header = p-row
    take(0xe3a08000, 0xe3a09000)
    dispatch = p
    take(0xe0855105, 0xe08ff105, 0xe1a00000)          # 5*skip; pc+8+20*skip
    first = p
    term = (0xe573c001, 0xe1a0c18c, 0xe18260dc, 0xe6188f16, 0xe6199f17)
    take(*(term*31))
    emit = p
    take(0xe6bf6078, 0xe6bf7079, 0xe1a08848, 0xe1a09849)
    store = p
    take(0xe8a003c0, 0xe2544001)
    require(jump(0x1a) == row, "row backedge")
    ret = p
    take(0xe49df008)
    require(p == parent and row+1 == 5, "parent or prologue")
    take(0xe573b001, 0xe040b20b, 0xe91b03c0)          # LDRB, SUB, LDMDB
    require(jump(0x0a) == store, "copy")
    copy_size = p-parent
    take(0xe6868818, 0xe6879819)
    require(jump(0xea) == dispatch and p == dense, "parent dispatch")
    take(0xe28550c0)
    take(*((0xe573c001, 0xe18c5405)*3))              # exactly three more bytes
    take(0xe3a08000, 0xe3a09000, 0xe3a0b102)
    for g in range(8):
        take(0xe3550000)
        done = jump(0x0a)
        loop = p
        take(0xe16fcf15, 0xe1a0e18c, 0xe18260de, 0xe1d55c3b, 0xe6188f16, 0xe6199f17)
        require(jump(0x1a) == loop and p == done and p-loop == 7, "CLZ/BICS loop")
        if g < 7:
            take(0xe2822c01, 0xe4915004)               # next bank, one low word
        else:
            take(0xe2422c07)
            require(jump(0xea) == emit, "restore table base")
    require(p == len(words), "code suffix")

    entries = set()
    for tag in range(256):
        diff = (tag-224) & 0xffffffff
        carry = diff+32 >= 2**32
        if tag < 192:
            require(not carry and (diff+32+192) & 0xffffffff == tag, "dense header")
            continue
        parent_flag = tag >= 224
        if tag == 224:
            require(diff == 0 and parent_header+copy_size+ret-store == row_cost(0, 1, False),
                    "copy price")
            continue
        skip = diff if parent_flag else (diff+32) & 0xffffffff
        require(parent_flag or carry, "direct header")
        t = 31-skip
        entry = dispatch+3+len(term)*skip
        # 255 is never produced. Even that case dispatches to the epilogue.
        require(first <= entry <= emit and words[entry:emit] == t*term, "indirect target")
        entries.add(entry)
        prefix = parent_header+dense-parent if parent_flag else dispatch-row
        require(prefix+2+ret-entry == row_cost(t, parent_flag, False) or tag == 255,
                "short price")
    require(len(entries) == 32, "incomplete ID tails")
    for t in range(32, 129):
        fixed = dense_header+p-dense-8*7+ret-emit
        require(fixed+7*t == row_cost(t, 0, True), "dense price")
    for d in range(1,257):
        top = 16*256 - ((d-1) << 4)
        require(top-16 == 16*(256-d) and 16 <= top <= 4096, "LDMDB bounds")
    for key in range(256):
        g, j = divmod(key, 32)
        v = 1 << (31-j)
        count = 32-v.bit_length()
        require(256*g+(count << 3) == 8*key <= 2040 and v == 0x80000000 >> count,
                "table offset or bit clear")
    return len(entries)


def verify(elf):
    addr, words = linked_words(elf, "tritEscapeARM") if elf else assemble()
    print(elf or SOURCE.name, hex(addr), 4*len(words), "bytes", check(words), "entry points")


def small():
    for n in range(129):
        for t in range(129+n):
            use = t < n and t <= 30
            size = 2+t if use else min(32, 1+n)
            require(size == min(32, 1+n, 2+t), "length minimum")
            if use:
                saving = row_cost(n, 0, n >= 32) - row_cost(t, 1, False)
                require(saving >= (2 if n <= 31 else 109), "parent price bound")
    # Widths 0..128, distance 1..256, both signs of ID 127, and a 256-ID
    # candidate that must be rejected even though the original row fits.
    b = tuple((-128, 127, (19*j+11)%256-128, (135*j+75)%256-128) for j in range(128))
    rows = [(-1,)*128]
    distances = [0]
    for i in range(1,257):
        r = list(rows[0])
        for j in range((i-1) % 32):
            r[127-j//2] += 1
        rows.append(tuple(r))
        distances.append(i)
    rows.append((1,)*128)
    distances.append(1)
    for n in range(129):
        r = [0]*128
        for j in range(n):
            r[(37*j+11*n) & 127] = 1-2*((j+n)&1)
        rows.append(tuple(r))
        distances.append(0)
    rows.extend(((-1,)*128, (1,)*128))
    distances.extend((0, 1))
    expected = tuple(tuple(sum(x*v for x,v in zip(row, col)) for col in zip(*b)) for row in rows)
    panel = Case("small", "manual", len(rows), rows, b, expected)
    hints = pack(f"<{len(rows)}H", *distances)
    for _, _, cost in evaluate(panel, hints):
        require(cost["peak"] == 32, "small record bound")

    def reject(blob, m):
        try:
            list(unpack(blob, m))
        except ValueError:
            return
        raise ValueError("unexpectedly accepted malformed frame")

    for a in (((0,)*128,), ((1,)*31+(0,)*97,), ((1,)*128,), ((-1,)*128, (1,)*128)):
        data = encode(a)
        for j in range(1, len(data)+1):
            reject(data[j:], len(a))
        reject(b"\0"+data, len(a))
    for bad in (b"\xff", b"\x00\xe0", b"\x00\x00\xdd", b"\x00\x01\xdd",
                b"\xff"+b"\xaa"*31, b"\x00"*32):
        reject(bad, 1)
    print("small", len(rows), "rows, truncations and malformed streams checked")


def choose(rows, hints, cap):
    """One matrix, one reader. Inputs are A, validated ref2 hints and capacity only."""
    require(cap in (2048,4096) and len(hints) == 2*len(rows), "selector")
    ring = [None]*256
    ref_score, ref_bytes = 616+5, 0
    skip_score, skip_bytes = (1348+19, 0) if cap == 2048 else (1342+7, 0)
    for i, (row, (d,)) in enumerate(zip(rows, iter_unpack("<H", hints))):
        p = sum(1 << j for j,x in enumerate(row) if x > 0)
        n = sum(1 << j for j,x in enumerate(row) if x < 0)
        t = (p | n).bit_count()
        if d:
            require(d <= min(i, 256), "selector parent")
            a, b = ring[(i-d) & 255]
            h = (a ^ p).bit_count() + (b ^ n).bit_count()
            if h <= min(30, t-1):
                t = h
            else:
                d = 0
        ring[i & 255] = (p, n)
        ref_score += row_cost(t, d, t >= 32)
        ref_bytes += min(32, 1+t+bool(d))

        # Nonempty groups of four columns, counted separately by sign.
        sizes = []
        for v in (p, n):
            v |= v >> 1
            v |= v >> 2
            for shift in (0, 64):
                sizes.append(((v >> shift) & 0x1111111111111111).bit_count())
        if cap == 2048:
            for j in range(2):
                h = sizes[j] + sizes[j+2]
                skip_score += 19+3*j+5*h if h <= 14 else 151+9*j
                skip_bytes += min(16, (h+5) & ~3)
        else:
            h = sum(sizes)
            short = h <= 29 and max(sizes) <= 15
            skip_score += 32+5*h if short else 301
            skip_bytes += ((h+6) & ~3) if short else 32
    return min((ref_score, ref_bytes, "escaperef"),
               (skip_score, skip_bytes, "skip"+str(cap//1024)))


def development(detail=False):
    from trit_book_review import cost, grouped, tables
    from trit_block_review import escape as previous
    from trit_block_sparse import compare as skip

    panels, plans = tables()
    recipes = grouped(plans)
    metadata = {c["case"]: c for c in panels}
    costs = defaultdict(lambda: defaultdict(Counter))
    wins = defaultdict(Counter)
    picks = defaultdict(Counter)
    digest = {k: sha256() for k in METHODS}
    for c in saved():
        hints = hints_for(c)
        scores = {}
        for name, stream, value in evaluate(c, hints):
            scores[name] = value
            digest[name].update(c.name.encode()+b"\0"+sha256(stream).digest())
        for name in ("raw", "ref2"):
            rec = recipes[c.name][name]
            v = cost(metadata[c.name], rec)
            scores[name] = dict(left=v["left_B"], total=v["total"], refs=int(rec["refs"]),
                                terms=int(rec["terms"]))
        scores["proposal"] = previous(c, hints)
        scores.update(skip(c))
        proposal, short = scores["proposal"], scores["escaperef"]
        require(all(proposal[k] == short[k] for k in ("left", "terms", "refs", "dense")),
                "proposal differs on this development panel")
        for band in ("all", c.band):
            for name, value in scores.items():
                for field in ("left", "total", "refs", "terms", "copies", "dense"):
                    costs[band][name][field] += value.get(field, 0)
                if name != "escaperef":
                    wins[band][name] += short["total"] < value["total"]
            wins[band]["panels"] += 1
        for cap in (2048, 4096):
            price, size, key = choose(c.rows, hints, cap)
            require((price, size, key) == min((scores[k]["total"], scores[k]["left"], k)
                    for k in ("escaperef", "skip"+str(cap//1024))), "A-only choice")
            for band in ("all", c.band):
                s = picks[band, cap]
                s["total"] += price
                s["left"] += size
                s[key] += 1
        if detail:
            print(c.name, " ".join(f"{k}={v['total']}/{v['left']}" for k, v in scores.items()))
    print("band method positions left_B terms parents copies dense escaperef_beats/panels")
    for band, group in costs.items():
        for key, record in group.items():
            win = "-" if key == "escaperef" else str(wins[band][key])
            print(band, key, *(record[k] for k in ("total", "left", "terms", "refs",
                                                    "copies", "dense")),
                  f"{win}/{wins[band]['panels']}")
    print("band capacity positions left_B escaperef skip")
    for (band, cap), s in picks.items():
        print(band, cap, s["total"], s["left"], s["escaperef"], s["skip"+str(cap//1024)])
    for key, h in digest.items():
        print(key, h.hexdigest())


def main():
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--asm", action="store_true", help="check source assembly")
    parser.add_argument("--elf", type=Path, help="check linked reader")
    parser.add_argument("--fixtures", action="store_true", help="check the 26 book inputs")
    parser.add_argument("--detail", action="store_true", help="also show every development case")
    args = parser.parse_args()
    small()
    if args.asm:
        verify(None)
    if args.elf:
        verify(args.elf)
    if args.fixtures or args.detail:
        development(args.detail)


if __name__ == "__main__":
    main()
