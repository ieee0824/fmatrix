"""Independent byte-book encoder, A32 counts and development-only comparison."""
import argparse
from collections import Counter
import csv
from functools import lru_cache
from hashlib import sha256
from pathlib import Path
from struct import iter_unpack, unpack_from

from armprobe.report import require
from four512_words import ROOT, assemble, linked_words, target
from trit_build_words import update_cost


SOURCE = ROOT/"internal/indexpanel/trit_bytebook_arm.s"
DIRECTORY = ROOT/"results/row-order/book"
NAMES = {"byte2": "tile2", "bytedual2": "tdual2", "byte4": "tile4", "bytedual4": "tdual4"}
EXPECTED = "9d9d565ca977a2c541afa79d2c73313a2882cc766dd8500272e9ae7b2e1d52df"


@lru_cache(maxsize=1)
def catalog():
    with (DIRECTORY/"cases.csv").open() as f:
        panels = list(csv.DictReader(f))
    with (DIRECTORY/"plans.csv").open() as f:
        options = {(r["case"], r["method"]): r for r in csv.DictReader(f)}
    require(len(panels) == 26 and len(options) == 520, "development roster")
    return {r["case"]: r for r in panels}, options


def load(name):
    panels, options = catalog()
    case = panels[name]
    frame = (ROOT/"build/row-groups-inputs"/(name+".pmm1")).read_bytes()
    require(sha256(frame).hexdigest() == case["frame"], "development frame")
    m = int(case["m"])
    b = 64+128*m
    start = b+512+((16*m+31) & ~31)
    a = frame[64:b]
    require(set(a) <= {0, 1, 255}, "ternary input")
    plans = {}
    for method, original in NAMES.items():
        plan = options[name, original]
        pos = start+int(plan["offset"])
        program = frame[pos:pos+4*int(plan["updates"])]
        require(sha256(program).hexdigest() == plan["program_sha"], "program")
        plans[method] = (plan, program)
    return a, plans, frame[b:b+512], frame[b+512:b+512+16*m]


def column_sets(a):
    """Two Python integers per column, one sign bit per input byte per row."""
    positive = bytes(i == 1 for i in range(256))
    negative = bytes(i == 255 for i in range(256))
    return [(int.from_bytes(a[j::128].translate(positive), "little"),
             int.from_bytes(a[j::128].translate(negative), "little")) for j in range(128)]


def encode(base, m, dual, slots, program):
    """All rows at once. In contrast the Go implementation uses 16-row tiles."""
    require(128 <= slots <= 512//(1+dual), "logical table")
    wide = (1+dual)*slots > 256
    count = (1+wide)*(2-dual)
    masks = base+[(0, 0)]*(slots-128)
    live = set(range(128))
    for op, in iter_unpack("<I", program):
        x, y, z, diff = op & 511, (op >> 9) & 511, op >> 23, (op >> 19) & 1
        require(not op & (1 << 18 | 7 << 20), "reserved bits")
        if dual:
            require(not ((x | z | diff) & 1), "dual alignment")
            x, y, z, diff = x//2, y//2, z//2, y & 1
        require(x != y and x in live and y in live and z < slots, "invalid operand")
        p, n = masks[x]
        u, v = masks[y]
        hp, hn = (p & v, n & u) if diff else (p & u, n & v)
        masks[x] = p-hp, n-hn
        masks[y] = (u-hn, v-hp) if diff else (u-hp, v-hn)
        require(masks[z] == (0, 0), "live overwrite")
        masks[z] = hp, hn
        live.add(z)
    lists = [[bytearray() for _ in range(count)] for _ in range(m)]
    for j, (pos, neg) in enumerate(masks):
        require(not pos & neg, "non-disjoint signs")
        if not (pos or neg):
            continue
        states = (pos | neg << 1).to_bytes(m, "little")
        if dual:
            bank = j//128
            for i, v in enumerate(states):
                if v:
                    lists[i][bank].append((2*j+v-1) & 255)
        else:
            for i, v in enumerate(states):
                if v:
                    bank = j//256 if v == 2 else count-1-j//256
                    lists[i][bank].append(j & 255)
    lo, hi, hist = bytearray(program), bytearray(), Counter()
    rows = []
    for parts in lists:
        terms = sum(map(len, parts))
        require(terms <= 128, "line support")
        rows.append(terms)
        for ids in parts:
            t, end = len(ids), len(ids) & ~3
            hist[t] += 1
            if t < 8:
                end = 0
            lo.extend(ids[:end])
            hi.append(255-t if t < 8 else 131-t)
            hi.extend(ids[end:])
    return bytes(lo+hi[::-1]), rows, hist


def check_product(left, b, answer, m, dual, slots, program):
    """Decode both banks using actual physical IDs and signed 4-tuples."""
    w = [None]*(slots*(1+dual))
    for j, x in enumerate(iter_unpack("<4b", b)):
        w[j*(1+dual)] = x
        if dual:
            w[2*j+1] = tuple(-v for v in x)
    for op, in iter_unpack("<I", program):
        x, y, z = op & 511, op >> 9 & 511, op >> 23
        sign = -1 if op & (1 << 19) else 1
        w[z] = tuple(s+sign*t for s, t in zip(w[x], w[y]))
        if dual:
            w[z+1] = tuple(-v for v in w[z])
    banks = 2 if len(w) > 256 else 1
    lo, hi = len(program), len(left)
    for i in range(m):
        total = [0]*4
        for sign in ((1,) if dual else (-1, 1)):
            for bank in (range(banks) if dual or sign < 0 else reversed(range(banks))):
                hi -= 1
                q, r = ((0, 255-left[hi]) if left[hi] >= 128 else divmod(131-left[hi], 4))
                ids = left[lo:lo+4*q]+left[hi-r:hi][::-1]
                lo += 4*q
                hi -= r
                for j in ids:
                    a0, a1, a2, a3 = w[256*bank+j]
                    total[0] += sign*a0
                    total[1] += sign*a1
                    total[2] += sign*a2
                    total[3] += sign*a3
        require(tuple(total) == unpack_from("<4i", answer, 16*i), "output")
    require(lo == hi, "stream boundary")


def list_cost(t):
    """Includes BL and the return, not any bank or sign operations."""
    require(0 <= t <= 128, "list length")
    q, r = divmod(t, 4)
    return 5+5*t if t < 8 else 11+17*q+5*r


def scan_cost(m, dual, wide, hist):
    require(sum(hist.values()) == m*(2-dual)*(1+wide), "list count")
    return 12+(10+3*(not dual)+2*wide)*m+sum(n*list_cost(t) for t, n in hist.items())


def panel_prices(name, verify=False, digest=None):
    a, plans, b, answer = load(name)
    base = column_sets(a)
    m = len(a)//128
    choices = {}
    for key, (plan, program) in plans.items():
        dual, slots, n = plan["dual"] == "1", int(plan["slots"]), len(program)//4
        wide = (1+dual)*slots > 256
        num = (1+wide)*(2-dual)
        left, rows, hist = encode(base, m, dual, slots, program)
        terms = sum(rows)
        require(len(left) == 4*n+terms+num*m and terms == int(plan["terms"]), "retained size")
        require(len(left)+terms-(num-(2-dual))*m == int(plan["left_B"]), "original size")
        if verify:
            check_product(left, b, answer, m, dual, slots, program)
        if digest is not None:
            digest.update(left)
        scan = scan_cost(m, dual, wide, hist)
        right = (616 if dual else 315)+update_cost(n, dual)
        old_scan = 4+4*terms+(11*m-rows.count(0) if dual else 15*m)
        choices[key] = dict(left=len(left), table=8*(1+dual)*slots, terms=terms,
                            scan=scan, right=right, total=right+scan, passes=1,
                            peak=max(rows)+num, read=0, write=16*m,
                            left_read=len(left), table_read=16*n+8*terms,
                            table_write=8*(128+n)*(1+dual), b_read=512,
                            old_left=int(plan["left_B"]), old_total=right+old_scan,
                            row_fit=sum(t+num <= 32 for t in rows), zeros=hist[0],
                            words=sum(t//4*v for t, v in hist.items() if t >= 8),
                            saved=sum(3*v for t, v in hist.items() if t < 8))
    return choices


def compare(c):
    """Use only the original development dictionary assigned to this panel."""
    name = c.name.replace("trit-", "book-", 1)
    panels, _ = catalog()
    require(name in panels and c.m == int(panels[name]["m"]), "development input")
    raw = bytes(v & 255 for row in c.rows for v in row)
    require(raw == load(name)[0], "development left")
    return panel_prices(name)


def development():
    digest = sha256()
    totals = {k: Counter() for k in NAMES}
    for name, panel in catalog()[0].items():
        m = int(panel["m"])
        for k, v in panel_prices(name, True, digest).items():
            totals[k].update({key: v[key] for key in (
                "left", "old_left", "total", "old_total", "scan", "right", "terms",
                "table_read", "table_write", "write", "row_fit", "zeros", "words", "saved")})
            totals[k].update(inputs=1, total_fit=int(v["left"] <= 32*m),
                             all_rows_fit=int(v["peak"] <= 32),
                             smaller=int(v["left"] < v["old_left"]))
    require(digest.hexdigest() == EXPECTED, "Go/Python stream digest")
    print("104 plans,", digest.hexdigest())
    for k, v in totals.items():
        print(k, dict(v))


def check(words):
    """Validate every word, including local BL/return and all possible headers."""
    pos = 0

    def take(*expected):
        nonlocal pos
        require(words[pos:pos+len(expected)] == expected, f"word +{pos*4:#x}")
        pos += len(expected)

    def branch(op):
        nonlocal pos
        where = target(words, pos, op)
        pos += 1
        return where

    ret, leave = 0xe49df008, 0xe1a0f00e
    take(0xe52de008, 0xe28d600c, 0xe896003f, 0xe0833001, 0xe0804204,
         0xe58d4004, 0xe3a0bb02, 0xe24bb008, 0xe3550003, 0x908ff105)
    fixed = pos+2  # one direct branch from the dispatch and the final return
    take(ret)
    entries = [branch(0xea) for _ in range(4)]
    calls = []
    for mode, start in enumerate(entries):
        require(start == pos, "mode entry")
        plain, wide = mode & 1, mode >> 1
        take(0xe3a08000, 0xe3a09000)
        calls.append(branch(0xeb))
        if wide:
            take(0xe2822b02)
            calls.append(branch(0xeb))
        if plain:
            take(0xe3a05000, 0xe6158f78, 0xe6159f79)
            calls.append(branch(0xeb))
        if wide:
            take(0xe2422b02)
            if plain:
                calls.append(branch(0xeb))
        take(0xe59dc004, 0xe6bf6078, 0xe6bf7079, 0xe1a08848, 0xe1a09849, 0xe8a003c0,
             0xe150000c)
        require(branch(0x1a) == start, "row loop")
        lists = (1+plain)*(1+wide)
        require(pos-start-lists == 10+3*plain+2*wide and fixed == 12, "mode cost")
        take(ret)
    get, add = 0xe18260d5, (0xe6188f16, 0xe6199f17)
    one = (0xe5735001, 0xe1a05185, get, *add)
    short = pos
    take(*(one*127))
    direct_end = pos
    take(leave)
    entry = pos
    require(set(calls) == {entry}, "all calls must share the positive reader")
    take(0xe173c0d1, 0xe09c510c, 0x408ff105, 0xe1a0512c, 0xe0855205, 0xe08ff105, 0)
    groups = pos
    four = (0xe4914004, 0xe00b5184, get, 0xe00b52a4, *add,
            get, 0xe00b56a4, *add, get, 0xe00b5aa4, *add, get, *add)
    take(*(four*32))
    tail = pos
    take(0xe20c5003, 0xe0855105, 0xe08ff105, 0)
    singles = pos
    take(*(one*3))
    end = pos
    take(leave)
    require(pos == len(words), "extra instructions")
    # The elementary bounds include noncanonical header values. The data
    # pointers and lengths themselves are supplied only by the private packer.
    for h in range(-128, 128):
        if h < 0:
            at = entry+4+5*h
            require(short <= at <= direct_end and (direct_end-at) % len(one) == 0,
                    "short jump")
            t = -h-1
            require((direct_end-at)//len(one) == t, "short width")
            count = 5+direct_end-at
            if t >= 8:
                continue
        else:
            at = groups+17*(h >> 2)
            rest = singles+5*(h & 3)
            require(groups <= at < tail and (tail-at) % len(four) == 0 and
                    singles <= rest <= end and (end-rest) % len(one) == 0,
                    "group or tail jump")
            t = 131-h
            require((tail-at)//17 == t//4 and (end-rest)//5 == t % 4, "group width")
            count = 11+tail-at+end-rest
            if not 8 <= t <= 128:
                continue
        require(count == list_cost(t), "canonical list cost")
    for t in range(129):
        q, r = divmod(t, 4)
        old = 8+3*(q != 0)+17*q+5*r
        require(old-list_cost(t) == 3*(t < 8), "direct vs quad-only")


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("elf", nargs="*", type=Path)
    cli.add_argument("--development", action="store_true")
    args = cli.parse_args()
    for elf in args.elf or [None]:
        code = linked_words(elf, "tritByteBookARM")[1] if elf else assemble(SOURCE)
        check(code)
        print(elf or SOURCE.name, len(code), "words,", 4*len(code), "bytes, 256 headers")
    if args.development:
        development()
