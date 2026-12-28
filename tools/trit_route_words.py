"""A32 byte-for-byte verification and position count for the ternary route."""
from argparse import ArgumentParser
from collections import Counter, defaultdict
from pathlib import Path
from struct import unpack_from

SOURCE = Path(__file__).resolve().parents[1]/"internal/indexpanel/trit_route_arm.s"


def require(ok, reason):
    if not ok:
        raise ValueError(reason)


def scan_cost(rows):
    """Count A32 instruction positions in the reader. copies includes the first."""
    cost, dest = 7, 0
    for t, mode, copies in rows:
        require(0 <= t <= 128 and mode in (0, 1, -1) and copies > 0, "invalid row")
        cost += 19 + 4*t + 5*(copies-1)
        dest += copies
    require(1 <= dest <= 8192, "destination count")
    return cost


def check(code):
    """Cover every instruction word, branch displacement, entry and exit."""
    code = tuple(code)
    p = 0

    def take(*words):
        nonlocal p
        require(code[p:p+len(words)] == words, f"unexpected word at +{4*p:#x}")
        p += len(words)

    def branch(op):
        nonlocal p
        require(p < len(code) and code[p] >> 24 == op, f"branch at +{4*p:#x}")
        delta = ((code[p] & 0xffffff) ^ 0x800000)-0x800000
        p += 1
        return p+1+delta

    load = 0xe174e0b2  # LDRH R14,[R4,#-2]!
    get = 0xe18260de   # LDRD R6,R7,[R2,R14]
    term = (get, load, 0xe61bbf16, 0xe61ccf17)
    pos = 0xe0d150b2
    write = (0xe1b05985, 0xe08057a5, 0xe88503c0)
    ret = 0xe49df008
    take(0xe52de008, 0xe28d500c, 0xe895001f, 0xe0833001, 0xe0434004, load)
    row = p
    take(pos, 0xe5738001, 0xe1b067a5, 0x2616bf7b, 0x2616cf7c, 0x13a0b000, 0x13a0c000)
    take(0xe3580080)
    pc = p
    take(0x908ff208, ret)
    base = p
    for _ in range(128):
        take(*term)
    promote = p
    take(0xe6bf607b, 0xe6bf707c, 0xe1a0884b, 0xe1a0984c, *write)
    next_row = branch(0x3a)
    copy = p
    take(pos, *write)
    require(branch(0x2a) == copy and p == next_row, "copy branches")
    take(0xe1510004)
    require(branch(0x9a) == row, "next representative")
    exit_at = p
    take(ret)
    require(p == len(code), "unexpected data or code")

    fixed = row + p-exit_at
    repeat = next_row-copy
    pre = pc+1-row
    post = copy-promote + exit_at-next_row
    require((fixed, repeat, pre, post) == (7, 5, 9, 10), "control costs")
    entries = set()
    for skip in range(256):
        if skip > 128:
            require(code[pc+1] == ret and pc+2 == base, "bad skip exit")
            continue
        t = 128-skip
        at = pc+2+4*skip
        entries.add(at)
        require(base <= at <= promote and code[at:promote] == term*t, "computed target")
        require(code[at:promote].count(load) == code[at:promote].count(get) == t,
                "overread or missing offset")
        for copies in (1, 2, 3, 256, 8192):
            for mode in (0, 1, -1):
                price = fixed + pre + promote-at + post + repeat*(copies-1)
                require(scan_cost([(t,mode,copies)]) == price, "scan formula")
    require(len(entries) == 129, "skip coverage")
    return len(entries)


def check_fields():
    """Decode the two flag-setting shifts for every possible position word."""
    for x in range(65536):
        temp = x >> 15
        carry = (x >> 14)&1
        s = temp-1723 if carry else 1723
        if temp:
            s = 0
        require(s == (0 if x&32768 else -1723 if x&16384 else 1723), "source mode")
        shift = x << 19
        require((shift >> 32)&1 == bool(x&8192), "copy carry")
        require((shift&0xffffffff) >> 15 == 16*(x&8191), "scatter byte offset")
    for bad in ([], [(-1,0,1)], [(129,0,1)], [(0,2,1)], [(0,0,0)], [(1,1,8193)]):
        try:
            scan_cost(bad)
        except ValueError:
            continue
        raise ValueError("bad row accepted")


def read_positions(data):
    """Mirror the one-halfword lookahead, including the final position sentinel."""
    n = unpack_from("<H", data)[0]
    lo, end = 2, len(data)
    hi = end-n-2
    positions = set()
    rows = []
    while True:
        end -= 1
        t = 128-data[end]
        require(0 <= t <= 128 and lo+2*t <= hi, "offset range")
        hi -= 2*t
        x = unpack_from("<H", data, lo)[0]
        mode = 0 if x&32768 else (-1 if x&16384 else 1)
        copies = 0
        while True:
            require(lo <= hi, "position outside stream")
            x = unpack_from("<H", data, lo)[0]
            dest = x&8191
            require(dest not in positions, "position repeated")
            positions.add(dest)
            copies += 1
            lo += 2
            if not x&8192:
                break
        rows.append((t,mode,copies))
        if lo > hi:
            break
    require(len(rows) == n and end == len(data)-n, "header consumption")
    require(lo == hi+2 and hi == 2*len(positions), "last offset must read last position")
    return rows


def fixtures():
    from trit_half_words import scan_cost as half_cost
    from trit_routes import cases, decode, routes
    from trit_table_words import table_cost

    total = defaultdict(Counter)
    for c in cases():
        widths = [sum(map(abs,row)) for row in c.rows]
        z, nz = widths.count(0), sum(widths)
        baseline = half_cost([(t,False) for t in widths])
        payload = 2*nz+c.m
        total["half"].update(inputs=1, outputs=c.m, terms=nz, empty=z, left=payload,
                             scan=baseline, right=table_cost(1))
        for name,data in routes(c).items():
            rows = read_positions(data)
            require(rows == decode(c,name,data), "route packet or signed result")
            m = sum(r[2] for r in rows)
            t = sum(r[0] for r in rows)
            require(c.m == m and len(data) == 2+2*(m+t)+len(rows), "payload bytes")
            right = table_cost(2 if name.endswith("4") else 1)
            scan = scan_cost(rows)
            extra = right-table_cost(1)
            margin = 4*(nz-t) - (3 + 14*len(rows) - 6*m + z + extra)
            require(margin == baseline-scan-extra, "switch boundary")
            require(payload-len(data) == 2*(nz-t)-2-m-len(rows), "size boundary")
            total[name].update(inputs=1, outputs=m, representatives=len(rows), terms=t,
                               extra=m-len(rows), left=len(data), scan=scan, right=right,
                               wins=margin>0, both=margin>0 and len(data)<payload,
                               public_wins=margin>0 and c.band=="difference")
    require(len(total)==7 and all(r["inputs"]==26 for r in total.values()),"fixture roster")
    for name,data in total.items():
        print(name,dict(data))


def verify(name, code, mutate):
    print(name, 4*len(code), "bytes,", check(code), "valid widths")
    if not mutate:
        return
    for i in range(len(code)):
        bad = list(code)
        bad[i] ^= 1
        try:
            check(bad)
        except ValueError:
            continue
        raise ValueError(f"missed mutation at +{4*i:#x}")
    print("mutations rejected", len(code))


def main():
    from four512_words import assemble, linked_words

    cli = ArgumentParser(description=__doc__)
    cli.add_argument("elf", type=Path, nargs="*")
    cli.add_argument("--mutations", action="store_true")
    cli.add_argument("--fixtures", action="store_true")
    args = cli.parse_args()
    check_fields()
    if not args.elf:
        verify(SOURCE.name, assemble(SOURCE), args.mutations)
    for path in args.elf:
        addr, code = linked_words(path, "tritRouteARM")
        verify(f"{path} {addr:#x}", code, args.mutations)
    if args.fixtures:
        fixtures()


if __name__ == "__main__":
    main()
