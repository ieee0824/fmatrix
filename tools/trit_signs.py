"""Packed sign-only A*B. Development sources and small exact tests only."""
from argparse import ArgumentParser
from collections import Counter
from hashlib import sha256
from pathlib import Path
from struct import iter_unpack, pack, pack_into, unpack_from

from armprobe.report import require
from trit_pilot import generated, make

NAMES = ("signs42", "signs44", "signs672", "signs674")
PATHS = (((4, 16), (4, 16)),
         ((4, 32),),
         ((6, 4),)*3 + ((7, 2),)*4,
         ((6, 8), (6, 4), (7, 4), (7, 4)))
# Per-group builder including its loop control; reader costs exclude these.
BUILD = {4: 78, 6: 218, 7: 413}
FIXED = (47, 25, 228, 132)
ROW = (173, 169, 116, 102)
LANE = (0, 2, 1, 3)
ROOT = Path(__file__).resolve().parents[1]
SOURCE = ROOT/"internal/indexpanel/trit_signs_arm.s"


def price(m, mode):
    require(mode in range(4) and 1 <= m <= 4096, "signed panel")
    path = PATHS[mode]
    p = len(path)
    stride = 16 if mode < 2 else 20
    terms = sum(g for _, g in path)*m
    build = sum(BUILD[w]*g for w, g in path)
    scan = FIXED[mode]+ROW[mode]*m
    cells = sum(g << w for w, g in path)
    rereads = sum(((1 << (w-3))-1)*g for w, g in path if w > 4)
    return dict(left=stride*m, table=max(g << (w+3) for w, g in path), terms=terms,
                scan=scan, right=build, total=scan+build, passes=p, peak=stride,
                read=8*m*(p-1), write=8*m*(p+1), a_read=stride*m, b_read=512+4*rereads,
                table_read=8*terms, table_write=8*cells,
                stack_read=(324, 296, 384, 252)[mode], stack_write=(148, 140, 116, 68)[mode])


def scan_cost(m, mode):
    return price(m, mode)["scan"]


def shape(w, g):
    if w == 6:
        return tuple(range(0, g, 2))+tuple(range(g-1, 0, -2))
    return tuple(range(g))


def encode(rows, mode):
    """Independent bit or displacement encoder; no helper bytes."""
    m = len(rows)
    require(all(len(row) == 128 and all(v == 1 or v == -1 for v in row) for row in rows),
            "only dense signs")
    require(1 <= m <= 4096 and mode in range(4), "sign mode")
    if mode < 2:
        return b"".join(sum((v == 1) << j for j, v in enumerate(row)).to_bytes(16, "little")
                        for row in rows)
    out = bytearray(20*m)
    start = column = 0
    for w, g in PATHS[mode]:
        order = shape(w, g)
        prev = [1 << w, 3 << w]
        for i, row in enumerate(rows):
            for pos, j in enumerate(order):
                q = sum((row[column+j*w+k] == 1) << k for k in range(w))
                rank = 0
                while q:
                    rank ^= q
                    q >>= 1
                address = (j << w)+rank
                bank = j//2 if w == 7 else 0
                d = abs(address-prev[bank])
                require(1 <= d <= (191 if w == 6 else 255), "unsigned distance")
                out[20*i+start+pos] = d
                prev[bank] = address
        column += w*g
        start += g
    require(column == 128 and start == 20, "all columns")
    return bytes(out)


def decode(c, data, mode):
    """Use direct sums for every table. Cross-check coefficients and outputs."""
    costs = price(c.m, mode)
    require(len(data) == costs["left"], "body length")
    dst = bytearray(16*c.m)
    start = column = 0
    for stage, (w, g) in enumerate(PATHS[mode]):
        table = []
        patterns = []
        for j in range(g):
            for rank in range(1 << w):
                q = rank if w == 4 else rank ^ (rank >> 1)
                signs = tuple(2*((q >> h) & 1)-1 for h in range(w))
                patterns.append(signs)
                table.append(tuple(sum(s*c.b[column+j*w+h][k] for h, s in enumerate(signs))
                                   for k in LANE))
        require(8*len(table) <= costs["table"], "table cap")
        cursor = [1 << w, 3 << w]
        for i in range(c.m):
            src = 8*(c.m+i)
            acc = list(unpack_from("<4h", dst, src)) if stage else [0]*4
            for t in range(g):
                if w == 4:
                    q = data[16*i+(start+t)//2]
                    slot, physical = 16*t+((q >> (4*(t % 2))) & 15), t
                else:
                    d = data[20*i+start+t]
                    if w == 6:
                        bank, reverse = 0, t == 0 or t > g//2
                        physical = 2*t if t < g//2 else 2*(g-t)-1
                    else:
                        bank, reverse, physical = t//2, not t % 2, t
                    cursor[bank] += -d if reverse else d
                    slot = cursor[bank]
                j = column+physical*w
                require(slot >> w == physical and patterns[slot] == c.rows[i][j:j+w],
                        "sign pattern or unintended bank")
                for k, value in enumerate(table[slot]):
                    acc[k] += value
                    require(abs(acc[k]) <= 16384, "partial sum")
            if stage == costs["passes"]-1:
                require(16*(i+1) <= src+8, "overwrote an unread row")
                pack_into("<4i", dst, 16*i, *(acc[k] for k in LANE))
            else:
                pack_into("<4h", dst, src, *acc)
        start += g
        column += w*g
    require(column == 128 and tuple(iter_unpack("<4i", dst)) == c.expected, "signed output")
    return b"".join(pack("<4h", *v) for v in table)


def compare(c):
    if not all(abs(x) == 1 for row in c.rows for x in row):
        return {}
    out = {}
    for mode, name in enumerate(NAMES):
        decode(c, encode(c.rows, mode), mode)
        out[name] = price(c.m, mode)
    return out


def development():
    # Exactly the two sign cases in trit_pilot.cases(), without materializing
    # the unrelated ternary panels.
    for m in (509, 4093):
        yield make("trit-sign-"+str(m), "sign", generated("sign", m, 78000+7*m+3),
                   82400+7*m+3)


def fixtures():
    from trit_walk_words import scan_cost as walk_cost
    hashes = [sha256() for _ in NAMES]
    for c in development():
        print(c.name, "walk2", walk_cost(c.m, 3)+217*32, "walk4", walk_cost(c.m, 6)+217*32)
        for mode, name in enumerate(NAMES):
            a = encode(c.rows, mode)
            hashes[mode].update(a)
            decode(c, a, mode)
            p = price(c.m, mode)
            print(name, *(p[k] for k in ("left", "table", "terms", "right", "scan", "total",
                                         "passes", "read", "write", "a_read", "b_read",
                                         "table_read", "table_write")))
    nibble = "3ab7a13da6b1e1cc6cb9a64fd92968325ef8a65a266aa4c41c8410cf6f22db3a"
    expected = (nibble, nibble,
                "a75a4f971f8b1686b72158bb96b489d2ae070286a31103ba775a9b05e9035f8e",
                "5d6cae4f23b1a2d8067d5845a0721bfea11601fdf338ee35cc13300ead59b24e")
    for name, h, target in zip(NAMES, hashes, expected):
        require(h.hexdigest() == target, "development wire")
        print(name, h.hexdigest())


MASK = (1 << 32)-1


def sx(x, bits):
    sign = 1 << (bits-1)
    return (x & (sign-1))-(x & sign)


def builders(words, lengths=None):
    """Identify the table generation loops by their input LDM."""
    if lengths is None:
        lengths = [BUILD[j] for j in (4, 6, 7)]
    result = set()
    sizes = []
    for i, ins in enumerate(words):
        if ins >> 24 == 0x1a:
            target = i+2+sx(ins, 24)
            if target < i and words[target] in (0xe8b10154, 0xe8910054):
                sizes.append(i+1-target)
                result.update(range(target, i+1))
    require(sizes == lengths, "builder size")
    return result


def check_words(words, build, c, mode):
    wire = encode(c.rows, mode)
    return execute(words, build, c, mode, wire, decode(c, wire, mode), price(c.m, mode))


def execute(words, build, c, mode, wire, end_table, cost, *, phase=0):
    """Word-level checker restricted to the integer instructions in this
    one routine. Count each fetched position, including a false condition.
    Track exact external byte traffic, register shifts and pre-index updates.
    """
    require(1 <= c.m <= 4096 and phase in (0, 1), "register check dimensions")
    mem = bytearray([0xbd])*0x28000
    a, b, dst, table, stack = 0x1000, 0x11000, 0x12000+4*phase, 0x23000, 0x100
    require(len(wire) <= b-a and cost["table"] <= len(mem)-table, "mapped size")
    mem[a:a+len(wire)] = wire
    mem[b:b+512] = bytes(v & 255 for row in c.b for v in row)
    pack_into("<6I", mem, stack+4, dst, a, b, table, c.m, mode)
    count = Counter()
    frame = cost.get("frame", 20)
    areas = (("stack", stack-frame, frame+28), ("a", a, len(wire)), ("b", b, 512),
             ("c", dst, 16*c.m), ("table", table, cost["table"]))

    def access(ptr, n=4, value=None):
        require(ptr % n == 0, "alignment")
        for name, base, size in areas:
            if base <= ptr and ptr+n <= base+size:
                if value is None:
                    count[name+"_read"] += n
                    return int.from_bytes(mem[ptr:ptr+n], "little")
                require(name in ("stack", "c", "table"), "input modified")
                count[name+"_write"] += n
                mem[ptr:ptr+n] = value.to_bytes(n, "little")
                return
        raise ValueError(("guard", ptr, n))

    regs = [0xABC12345]*16
    regs[13], regs[14], regs[15] = stack, MASK, 0
    pc = steps = built = 0
    z = carry = False
    seen = set()
    while regs[15] != MASK:
        require(0 <= pc < len(words) and steps < 50000 + 256*c.m, "branch")
        seen.add(pc)
        ins = words[pc]
        steps += 1
        built += int(pc in build)
        pc += 1
        if not {14: True, 0: z, 1: not z, 2: carry, 3: not carry}[ins >> 28]:
            continue
        x, d, y = (ins >> 16) & 15, (ins >> 12) & 15, ins & 15
        if (ins >> 24) & 15 == 10:                         # B
            pc += 1 + sx(ins, 24)
        elif (ins >> 23) & 31 in (17, 18):                 # LDM/STM, IA or DB
            delta = 4*(ins & 0xffff).bit_count() if ins & (1 << 24) else 0
            ptr = regs[x] - delta
            for j in range(16):
                if ins & (1 << j):
                    if ins & (1 << 20):
                        regs[j] = access(ptr)
                    else:
                        access(ptr, value=regs[j])
                    ptr += 4
            if ins & (1 << 21):
                regs[x] = ptr-delta
        elif ins & 0x0ff00ff0 in (0x06100f10, 0x06100f70):  # SADD16 / SSUB16
            s = -1 if ins & 0x60 else 1
            regs[d] = sum(((sx(regs[x] >> k, 16)+s*sx(regs[y] >> k, 16)) & 65535) << k
                          for k in (0, 16))
        elif ins & 0x0ff003f0 == 0x06800070:                # SXTB16 / SXTAB16
            rot = 8*((ins >> 10) & 3)
            acc = regs[x] if x != 15 else 0
            regs[d] = sum((((acc >> k)+sx(regs[y] >> ((k+rot) % 32), 8)) & 65535) << k
                          for k in (0, 16))
        elif ins & 0x0fff0ff0 == 0x06bf0070:                # SXTH
            regs[d] = sx(regs[y], 16) & MASK
        elif ins & 0x0f500ff0 == 0x010000d0:               # LDRD by register
            require(d % 2 == 0 and x not in (d, d+1) and y not in (d, d+1), "LDRD operands")
            ptr = regs[x]+(regs[y] if ins & (1 << 23) else -regs[y])
            v = access(ptr, 8)
            regs[d], regs[d+1] = v & MASK, v >> 32
            if ins & (1 << 21):
                regs[x] = ptr
        elif ins in (0xe15140b4, 0xe15140b6):               # LDRH R4,[R1,#-4 or #-6]
            regs[4] = access(regs[1]-(ins&15),2)
        elif ins in (0xe0d131b4, 0xe0d130b4):               # LDRH R3,[R1],#20 or #4
            regs[3] = access(regs[1], 2)
            regs[1] += 20 if ins == 0xe0d131b4 else 4
        elif ins & 0x0e400000 == 0x04000000:               # word LDR / STR
            offset = ins & 4095
            addr = regs[x]+(offset if ins & (1 << 23) else -offset)
            before = ins & (1 << 24)
            ptr = addr if before else regs[x]
            if ins & (1 << 20):
                regs[d] = access(ptr)
            else:
                access(ptr, value=regs[d])
            if not before or ins & (1 << 21):
                regs[x] = addr
        elif ins & 0x0c000000 == 0:
            if ins & (1 << 25):
                rot = ((ins >> 8) & 15)*2
                v = ins & 255
                v = ((v >> rot) | (v << (32-rot))) & MASK
            else:
                require(not ins & 16, "unexpected shift register")
                shift, typ = (ins >> 7) & 31, (ins >> 5) & 3
                require(typ!=3 or shift!=0,"unexpected RRX")
                v = (regs[y] << shift, regs[y] >> shift, sx(regs[y], 32) >> shift,
                     (regs[y]>>shift) | (regs[y]<<(32-shift)))[typ] & MASK
            op, arg = (ins >> 21) & 15, regs[x]
            if ins & (1 << 20):                            # CMP, SUBS, TST
                require(op in (2, 8, 10), "flag source")
                if op == 8:
                    # A rotated immediate sets C from bit 31. The unrotated
                    # TST preserves the previous carry.
                    require(ins & (1 << 25), "TST immediate")
                    if rot:
                        carry = bool(v & (1<<31))
                    z = (arg & v) == 0
                else:
                    carry, z = arg >= v, arg == v
            if op not in (8, 10):
                regs[d] = {0: arg & v, 2: arg-v, 3: v-arg, 4: arg+v, 12: arg|v, 13: v, 14: arg & ~v}[op] & MASK
        else:
            raise ValueError(("unsupported word", pc-1, hex(ins)))
    require(regs[10] == 0xABC12345 and regs[13] == stack, "register or frame damage")
    require((built, steps-built) == (cost["right"], cost["scan"]),
            f"positions mode={mode} got={built}/{steps-built} expected={cost['right']}/{cost['scan']}")
    require(tuple(iter_unpack("<4i", mem[dst:dst+16*c.m])) == c.expected, "A32 result")
    require(mem[table:table+cost["table"]] == end_table, "final A32 table")
    for k in ("a_read", "b_read", "table_read", "table_write", "read", "write",
              "stack_read", "stack_write"):
        require(count["c_"+k if k in ("read", "write") else k] == cost[k], f"traffic {k} expected {cost[k]}, counts {count}")
    return seen


def edge_rows():
    rows = [(-1,)*128, (1,)*128]
    for i in range(130):
        row = []
        for g, w in enumerate((6,)*12 + (7,)*8):
            mask = (1 << w)-1
            rank = mask*((i+g) & 1) if i < 2 else (i-2+31*g) & mask
            gray = rank ^ (rank >> 1)
            row.extend(2*((gray >> j) & 1)-1 for j in range(w))
        rows.append(tuple(row))
    return rows


def check(words):
    rows = edge_rows()
    gen, visited = builders(words), set()
    for m in (1, 3, 132):
        c = make("small", "small", rows[:m], 61+m)
        for mode in range(4):
            visited |= check_words(words, gen, c, mode)
    require(visited == set(range(len(words))), "unexercised positions")
    # Every pair of adjacent ranks and the larger jump in a six-bit tour.
    for gap, n in ((64, 64), (128, 64), (128, 128)):
        for u in range(n):
            for v in range(n):
                require(1 <= gap-u+v <= 255, "distance bound")
    invalid = ((0,)+(1,)*127,)
    try:
        encode(invalid, 2)
    except ValueError:
        pass
    else:
        raise AssertionError("zero accepted")
    print("checked", len(words), "A32 positions", 4*len(words), "bytes")


if __name__ == "__main__":
    from four512_words import assemble, linked_words
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("elf", nargs="*")
    parser.add_argument("--fixtures", action="store_true")
    args = parser.parse_args()
    words = assemble(SOURCE)
    check(words)
    for filename in args.elf:
        address, linked = linked_words(filename, "tritSignsARM")
        require(words == linked, "changed during link")
        print(filename, hex(address), len(linked), "positions")
    if args.fixtures:
        fixtures()
