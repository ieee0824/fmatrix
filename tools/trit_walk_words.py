"""A32 reflected ternary table generation, cyclic displacement and pass checks."""
import argparse
import csv
from hashlib import sha256
from pathlib import Path
from struct import iter_unpack, pack_into, unpack_from

from armprobe.report import require
from four512_words import ROOT, assemble, linked_words, target
from trit_block_basis import gray


SOURCE = ROOT/"internal/indexpanel/trit_walk_arm.s"
LAYOUT = {32: ("walkbig", 27, 138), 6: ("walk4", 179, 169), 3: ("walk2", 343, 204)}
EXPECTED = {
    32: "6e29b57276cc3c8bb78d52673bb367a925b3e26a8c72d79bf0977fa9317f671e",
    6: "8ba0d3a8ba5326d5391b0dbb498ae12cd24709719c8a77bccf3983b5813ac909",
    3: "98e014eba370501fbad545abdd066bd6d3f3536fe181f6566b983d7e7b7ceb8f",
}
RET = 0xe49df010
PLUS = (0xe6188f16, 0xe6199f17)
PLUS45 = (0xe6188f14, 0xe6199f15)
EMIT = (0xe6bf4078, 0xe6bf5079, 0xe1a06848, 0xe1a07849, 0xe8a000f0)


def scan_cost(m, groups):
    require(isinstance(m, int) and m > 0 and groups in LAYOUT, "walk shape")
    _, fixed, row = LAYOUT[groups]
    return fixed+row*m


def compare(c):
    result = {}
    for groups, (name, _, _) in LAYOUT.items():
        scan, right = scan_cost(c.m, groups), 217*32
        result[name] = dict(left=32*c.m, table=648*groups, terms=32*c.m, right=right,
                            scan=scan, total=right+scan, passes=(31+groups)//groups)
    return result


def check(words):
    """Cover each instruction, including all 80 updates and every LDRD sign."""
    pos = 0

    def take(*values):
        nonlocal pos
        require(words[pos:pos+len(values)] == values, f"instruction at +{4*pos:#x}")
        pos += len(values)

    def jump(op=0x1a):
        nonlocal pos
        dest = target(words, pos, op)
        pos += 1
        return dest

    def row(groups, first):
        start = pos
        if groups == 3:
            take(0xe5d15001, 0xe5d1c002, 0xe4d14020, 0xe1a04184, 0xe1a05185)
        else:
            take(0xe1d130b2, 0xe1d1c0b4, 0xe0d152b0, 0xe00b4185, 0xe00b52a5)
        if first:
            take(0xe12280d4)
        else:
            take(0xe8900300, 0xe12260d4, *PLUS)
        if groups == 3:
            take(0xe1a260d5, 0xe1a0418c, *PLUS, 0xe12260d4, *PLUS)
        else:
            take(0xe1a260d5, 0xe00b4183, *PLUS, 0xe00b52a3,
                 0xe1a260d4, 0xe00b418c, *PLUS, 0xe1a260d5, 0xe00b52ac, *PLUS,
                 0xe12260d4, *PLUS, 0xe12260d5, *PLUS)
        take(0xe8a00300, 0xe25ee001)
        require(jump() == start, "partial row backedge")
        return pos-start

    take(0xe52de010, 0xe59d101c, 0xe3a03000)
    stage = pos
    take(0xe59dc028, 0xe353001e, 0x03a0c002, 0xe081e20c, 0xe58de00c,
         0xe58d3008, 0xe59d0020)
    group = pos
    take(0xe8b10154, 0xe58d1004)
    for k in (2, 4, 6, 8):
        take(0xe68f0470 | (k+1) << 12 | k)
    for k in (2, 4, 6, 8):
        take(0xe68f0070 | k << 12 | k)
    take(0xe3a01000, 0xe3a0b000)
    for step, (j, sign) in enumerate(gray(4)[2], 1):
        reg = 2+2*j
        subtract = 0x60 if sign < 0 else 0
        if step & 1:
            take(0xe611cf10 | subtract | reg, 0xe61bef11 | subtract | reg, 0xe8a05802)
        else:
            take(0xe61c1f10 | subtract | reg, 0xe61ebf11 | subtract | reg)
    take(0xe8a00802, 0xe59d1004, 0xe59de00c, 0xe151000e)
    require(jump() == group and pos-group == 217, "table traversal")
    after = pos
    take(0xe59d0014, 0xe59d1018, 0xe59d2020, 0xe59d3008,
         0xe0811003, 0xe2822fa2, 0xe3a0bb02, 0xe24bb008, 0xe59de024, 0xe353001e)
    tail = jump(0x0a)
    common_tail = pos-after
    take(0xe59d4028, 0xe3540020)
    full = jump(0x0a)
    common_full = pos-after
    take(0xe080018e, 0xe3540006)
    six = jump(0x0a)
    take(0xe3530000)
    later3 = jump()
    common = pos-after
    first3 = row(3, True)
    advance = jump(0xea)
    require(pos == later3, "three-group continuation")
    rest3 = row(3, False)
    require(jump(0xea) == advance and pos == six, "three-group dispatch")
    take(0xe3530000)
    later6 = jump()
    first6 = row(6, True)
    require(jump(0xea) == advance and pos == later6, "six-group continuation")
    rest6 = row(6, False)
    require(pos == advance, "six-group fallthrough")
    take(0xe59d3008, 0xe59d4028, 0xe0833004, 0xe59d1004)
    require(jump(0xea) == stage and pos == tail, "next group set")
    take(0xe080318e)
    last = pos
    take(0xe0d1c2b0, 0xe8b30300, 0xe00b418c, 0xe00b52ac,
         0xe12260d4, *PLUS, 0xe1a260d5, *PLUS, *EMIT, 0xe25ee001)
    require(jump() == last, "final row backedge")
    two = pos-last
    take(RET)
    require(pos == full, "resident table dispatch")
    take(0xe080e20e, 0xe58de00c)
    bulk = pos
    for k in range(8):
        if k % 2 == 0:
            take(0xe8b11008)
        reg = 3 if k % 2 == 0 else 12
        first = 0xe12280d6 if not k else (0xe1a240d6 if k <= 4 else 0xe12240d6)
        other = 0xe1a260de if k < 4 else 0xe12260de
        third = 0xe1a240de if k < 4 else 0xe12240de
        take(0xe00b6180 | reg, 0xe00be2a0 | reg, first, other, 0xe00be6a0 | reg)
        if k:
            take(*PLUS45)
        take(third, 0xe00beaa0 | reg, *PLUS, other, *PLUS45, *PLUS)
    take(0xe59de00c, *EMIT, 0xe150000e)
    require(jump() == bulk, "full row backedge")
    big = pos-bulk
    take(RET)
    require(pos == len(words), "unexpected words")
    for m in (1, 17, 4096):
        fixed = stage + group-stage + common_full + bulk-full + 1
        require(fixed+big*m == scan_cost(m, 32), "resident count")
        for n, f, r in ((3, first3, rest3), (6, first6, rest6)):
            runs = 30//n
            fixed = (stage+(runs+1)*(group-stage)+runs*(common+tail-advance)
                     + (runs if n == 3 else 1)+common_tail+last-tail+1)
            require(fixed+(f+(runs-1)*r+two)*m == scan_cost(m, n), "streaming count")


def check_distances():
    """Both possible group gaps, both directions and every pair of ordinals."""
    for n in (2, 3, 6, 32):
        order = [2*j if 2*j < n else 2*(n-j)-1 for j in range(n)]
        require(sorted(order) == list(range(n)) and order[-1] == 1, "group cycle")
        for j, here in enumerate(order):
            step = here-order[j-1]
            require(1 <= abs(step) <= 2 and (step > 0) == (0 < j <= n//2),
                    "cycle direction")
    for gap in (-2, -1, 1, 2):
        for prev in range(81):
            for nxt in range(81):
                delta = abs(81*gap+nxt-prev)
                require(1 <= delta <= 242 and prev+(delta if gap > 0 else -delta)
                        == 81*gap+nxt, "distance")


def encode(ids, m, groups):
    body = bytearray(32*m)
    for start in range(0, 32, groups):
        n = min(groups, 32-start)
        order = [*range(0, n, 2), *reversed(range(1, n, 2))]
        cursor = 81
        for i in range(m):
            at = 32*i+start
            for j, physical in enumerate(order):
                next_pos = 81*physical + ids[at+physical]
                body[at+j] = abs(next_pos-cursor)
                cursor = next_pos
    return body


def scan(raw, b, m, groups, ids):
    """Recreate each table from the 80 signed moves, using the output tail."""
    moves = gray(4)[2]
    out = bytearray(16*m)
    for start in range(0, 32, groups):
        n = min(groups, 32-start)
        table = []
        for g in range(start, start+n):
            value = (0, 0, 0, 0)
            table.append(value)
            for j, s in moves:
                value = tuple(u+s*v for u, v in zip(value, b[4*g+j]))
                table.append(value)
        cursor = 81
        for row in range(m):
            offset = 32*row+start
            if start:
                x, z, y, t = unpack_from("<4h", out, 8*(m+row))
            else:
                x = y = z = t = 0
            for j in range(n):
                step = raw[offset+j]
                cursor += step if 1 <= j <= n//2 else -step
                g = 2*j if 2*j < n else 2*(n-j)-1
                require(cursor == 81*g+ids[offset+g], "wrong cell")
                u, v, h, k = table[cursor]
                x += u
                y += v
                z += h
                t += k
            if start+n == 32:
                pack_into("<4i", out, 16*row, x, y, z, t)
            else:
                pack_into("<4h", out, 8*(m+row), x, z, y, t)
    return out


def development():
    with (ROOT/"results/row-order/book/cases.csv").open() as f:
        cases = list(csv.DictReader(f))
    require(len(cases) == 26, "development inputs")
    total, digests = 0, {n: sha256() for n in LAYOUT}
    ranks = {bytes(v & 255 for v in row): i for i, row in enumerate(gray(4)[0])}
    for case in cases:
        name, m = case["case"], int(case["m"])
        frame = (ROOT/"build/row-groups-inputs"/(name+".pmm1")).read_bytes()
        require(sha256(frame).hexdigest() == case["frame"], "development frame")
        b0 = 64+128*m
        ids = bytes(ranks[frame[i:i+4]] for i in range(64, b0, 4))
        b = list(iter_unpack("<4b", frame[b0:b0+512]))
        want = frame[b0+512:b0+512+16*m]
        for n, digest in digests.items():
            left = encode(ids, m, n)
            require(scan(left, b, m, n, ids) == want, f"{name} groups={n}")
            digest.update(left)
        total += m
    require(total == 34738, "row count")
    for n, digest in digests.items():
        require(digest.hexdigest() == EXPECTED[n], f"left stream {n}")
        _, fixed, row_cost = LAYOUT[n]
        print(n, "groups,", 4*total, "answers,", digest.hexdigest(),
              (fixed+6944)*len(cases)+row_cost*total, "instruction positions")


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("elf", nargs="*", type=Path)
    cli.add_argument("--development", action="store_true")
    args = cli.parse_args()
    for elf in args.elf or [None]:
        words = linked_words(elf, "tritWalkARM")[1] if elf else assemble(SOURCE)
        check(words)
        print(elf or SOURCE.name, len(words), "words,", 4*len(words), "bytes")
    check_distances()
    if args.development:
        development()
