"""Check the unrolled positive/negative A32 reader, without executing ARM."""
from argparse import ArgumentParser
from pathlib import Path
from struct import pack, unpack_from

from armprobe.report import require


SOURCE = Path(__file__).resolve().parents[1]/"internal/indexpanel/trit_split_arm.s"


def scan_cost(rows):
    """A32 leaf only, given (negative count, positive count) per original row."""
    m = terms = 0
    for u, v in rows:
        require(isinstance(u, int) and isinstance(v, int) and
                0 <= u <= 128 and 0 <= v <= 128, "split counts")
        m += 1
        terms += u+v
    require(m > 0, "empty split scan")
    return 4+15*m+4*terms


def check(words):
    """Validate every word first, then every reachable pair of computed PCs."""
    from four512_words import target

    code = tuple(words)
    load = 0xe0d150b2  # LDRH R5,[R1],#2
    get = 0xe18260d5   # LDRD R6,R7,[R2,R5]
    plus = (load, get, 0xe6188f16, 0xe6199f17)
    minus = (load, get, 0xe6188f76, 0xe6199f77)
    ret = 0xe28ef000
    p = 0

    def take(*expected):
        nonlocal p
        require(code[p:p+len(expected)] == expected, f"split instruction +{4*p:#x}")
        p += len(expected)

    take(0xe28d5004, 0xe895001f, 0xe0833001)  # LEAF, load five arguments, R3 += R1
    row = p
    take(0xe5735001, 0xe573c001, 0xe3a08000, 0xe3a09000)
    take(0xe3550080, 0x935c0080)  # CMP R5,#128 and CMPLS R12,#128
    pos_pc = p
    take(0x908ff205, ret)          # ADDLS PC,PC,R5,LSL #4
    for _ in range(128):
        take(*plus)
    neg_pc = p
    take(0xe08ff20c, ret)          # ADD PC,PC,R12,LSL #4
    for _ in range(128):
        take(*minus)
    emit = p
    # SXTH R6,R8; SXTH R7,R9; ASR R8,R8,#16; ASR R9,R9,#16.
    take(0xe6bf6078, 0xe6bf7079, 0xe1a08848, 0xe1a09849)
    take(0xe8a003c0, 0xe2544001)   # STMIA R0!,{R6-R9}; SUBS R4,R4,#1
    require(p < len(code) and target(code, p, 0x1a) == row, "split row loop")
    p += 1
    done = p
    take(ret)
    require(p == len(code), "unexpected data or literal pool")

    def entries(pc, end, slot):
        starts = []
        for skip in range(129):
            at = pc+2+4*skip
            count = 128-skip
            require(at == end-4*count, "landing address")
            require(code[at:end] == slot*count, "signed slot order")
            require(code[at:end].count(load) == code[at:end].count(get) == count,
                    "offset/table load count")
            starts.append(at)
        return starts

    pos = entries(pos_pc, neg_pc, plus)
    neg = entries(neg_pc, emit, minus)
    fixed = row + p-done
    valid = invalid = 0
    for sv in range(256):
        for su in range(256):
            # A32 LS means C is clear or Z is set. CMPLS keeps the
            # first flags if the first comparison was unsigned HI.
            carry, zero = sv >= 128, sv == 128
            if not carry or zero:
                carry, zero = su >= 128, su == 128
            jump = not carry or zero
            require(jump == (sv <= 128 and su <= 128), "guard condition")
            if not jump:
                require(code[pos_pc+1] == ret and load not in code[row:pos_pc],
                        "invalid header touches a selector")
                invalid += 1
                continue
            u, v = 128-su, 128-sv
            cost = pos_pc-row+1 + neg_pc-pos[sv]+1 + done-neg[su]
            require(fixed+cost == scan_cost([(u, v)]), "split price")
            valid += 1
    require(valid == 129**2 and valid+invalid == 65536, "dispatch coverage")
    require(fixed == 4 and code[row:pos_pc].count(0xe5735001) == 1 and
            code[row:pos_pc].count(0xe573c001) == 1, "headers or fixed price")
    return valid, invalid


def mutate(words):
    for i in range(len(words)):
        changed = list(words)
        changed[i] ^= 1
        try:
            check(changed)
        except ValueError:
            continue
        raise ValueError(f"undetected word change at +{4*i:#x}")
    print("mutations rejected", len(words))


def packet(ids):
    """Pair of lists per row, positive first on wire. Contains no external header."""
    low, high = bytearray(), bytearray()
    for pos, neg in ids:
        for slots in (pos, neg):
            require(len(slots) <= 128, "too many selectors")
            high.append(128-len(slots))
            for index in slots:
                require(0 <= index <= 511, "non-table slot")
                low.extend(pack("<H", 8*index))
    return low+high[::-1]


def walk(data, table, m):
    """Walk actual bytes. Table halfword lanes are 0,2,1,3 in memory."""
    lo, hi = 0, len(data)
    out, lengths = [], []
    for _ in range(m):
        hi -= 2
        require(hi >= lo, "short header")
        v, u = 128-data[hi+1], 128-data[hi]
        require(0 <= min(v, u) and lo+2*(u+v) <= hi, "bad count")
        lengths.append((u, v))
        a = b = c = d = 0
        for sign, count in ((1, v), (-1, u)):
            for _ in range(count):
                offset, = unpack_from("<H", data, lo)
                lo += 2
                require(offset % 8 == 0 and offset+8 <= len(table), "bad table offset")
                x, z, y, w = unpack_from("<4h", table, offset)
                a += sign*x
                b += sign*y
                c += sign*z
                d += sign*w
                require(-32768 <= min(a,b,c,d) and max(a,b,c,d) <= 32767, "halfword range")
        out.append((a,b,c,d))
    require(lo == hi, "unconsumed stream")
    return tuple(out), lengths


def corners():
    for invalid in ([], [(-1,0)], [(0,-1)], [(129,0)], [(0,129)], [(1.5,1)]):
        try:
            scan_cost(invalid)
        except ValueError:
            continue
        raise ValueError("invalid length accepted")
    # Mode 3 supplies +B and +2B in adjacent physical slots. Compare
    # doubled references with two adjacent copies of the same singleton.
    b = [(-128,127,j-64,63-j) for j in range(128)]
    table = b"".join(pack("<4h", h*x, h*z, h*y, h*w)
                     for x,y,z,w in b for h in (1,2))
    data = packet([([0,0],[254,254]), ([1],[255]), ([],[]), ([255],[0])])
    got, lens = walk(data, table, 4)
    ref = tuple(2*(x-y) for x,y in zip(b[0], b[127]))
    require(got == (ref, ref, (0,)*4, tuple(2*y-x for x,y in zip(b[0], b[127]))),
            "doubled selector or lane order")
    require(lens == [(2,2),(1,1),(0,0),(1,1)] and len(data) == 24, "paired headers")
    require(scan_cost(lens) == 96, "multiple rows")
    # A full 4 KiB table with the most distant legal offset.
    data = packet([([511]*128, [0]*128), ([], [511])])
    got, lens = walk(data, bytes(4088)+pack("<4h", -128, 5, 7, 127), 2)
    require(got == ((-16384,896,640,16256), (128,-7,-5,-127)) and
            lens == [(128,128),(1,0)], "4 KiB last slot")


def fixtures():
    from trit_pilot import cases

    count = m = terms = left = prices = 0
    for c in cases():
        table = b"".join(pack("<4h", x, z, y, w) for x,y,z,w in c.b)
        data = packet(([j for j,v in enumerate(row) if v > 0],
                       [j for j,v in enumerate(row) if v < 0]) for row in c.rows)
        got, lens = walk(data, table, c.m)
        require(got == c.expected and lens == [(r.count(-1),r.count(1)) for r in c.rows],
                c.name+" split order")
        count += 1
        m += c.m
        terms += sum(u+v for u,v in lens)
        left += len(data)
        prices += scan_cost(lens)
    require((count,m,terms) == (26,34738,2066387), "pilot inputs")
    require(prices == 4*count+15*m+4*terms and left == 2*(m+terms), "pilot totals")
    print("mode 0", count, "panels", m, "rows", terms, "terms", left, "bytes", prices, "scan")


def main():
    from four512_words import assemble, linked_words

    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--mutations", action="store_true")
    cli.add_argument("--fixtures", action="store_true")
    cli.add_argument("elf", type=Path, nargs="?")
    args = cli.parse_args()
    corners()
    if args.elf is None:
        name, words = SOURCE.name, assemble(SOURCE)
    else:
        address, words = linked_words(args.elf, "tritSplitARM")
        name = f"{args.elf} {address:#x}"
    valid, invalid = check(words)
    print(name, 4*len(words), "bytes", valid, "valid", invalid, "rejected")
    if args.mutations:
        mutate(words)
    if args.fixtures:
        fixtures()


if __name__ == "__main__":
    main()
