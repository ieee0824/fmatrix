"""Check the A32 in-place right-table program without executing a guest."""
from argparse import ArgumentParser
from collections import Counter, defaultdict
from csv import DictReader
from hashlib import sha256
from pathlib import Path
from struct import iter_unpack, unpack_from

from armprobe.report import require
from four512_words import ROOT, SOURCE, RET, SUM, assemble, linked_words
from half512_words import branch


TABLE = SOURCE.with_name("reclaim_table_arm.s")


def table_cost(n, alignment=0):
    """The caller skips the ARM helper if there is no extra instruction."""
    if n == 0:
        return 0
    peel = min(n, alignment & 3)
    if peel == n:
        return 7+15*n
    q, r = divmod(n-peel, 4)
    return 13+15*peel+35*q+(0, 12, 21, 29)[r]


def body(n, peel=False):
    """Build the required opcodes from the logical byte index of each ID."""
    def extract(j, dst):
        if peel:
            return 0xe1a00180 | dst << 12 | (4, 5, 11)[j]
        word, lane = divmod(j, 4)
        if n == 1 and j == 2:  # z came from the separate final byte.
            word, lane = 2, 0
        shift = (3 << 7) if not lane else (8*lane-3) << 7 | 0x20
        return 0xe0030000 | dst << 12 | shift | (4, 5, 11)[word]

    code = [extract(0, 12)]
    for k in range(n):
        x, y = (14, 12) if k & 1 else (12, 14)
        code.extend((extract(3*k+1, y), 0xe18060d0 | x,   # LDRD x
                     extract(3*k+2, x), 0xe18080d0 | y))  # LDRD y
        if k+1 < n:
            code.append(extract(3*k+3, y))  # Just the offset, never its contents.
        elif n == 4 or peel:
            code.append(0xe2522000 | n)  # SUBS, C/N/Z/V preserved by SADD16.
        code.extend((*SUM, 0xe18080f0 | x))  # STRD z
    return tuple(code)


def check(w):
    require(len(w) == 121, "table update size")
    require(w[:7] == (0xe52de008, 0xe59d000c, 0xe59d1010, 0xe59d2014,
                      0xe3a030ff, 0xe1a03183, 0xe3110003), "arguments or mask")
    branch(w, 7, 0x1a, 107)
    require(w[8] == 0xe2522004, "first count")
    branch(w, 9, 0x4a, 45)
    require(w[10:44] == (0xe8b10830, *body(4)), "12-byte update group")
    branch(w, 44, 0xaa, 10)
    require(w[45] == 0xe2922004 and w[47] == 0xe3520002, "tail count")
    branch(w, 46, 0x0a, 76)
    branch(w, 48, 0x3a, 96)
    branch(w, 49, 0x0a, 77)
    require(w[50:77] == (0xe8b10030, 0xe5d1b000, *body(3), RET), "9-byte tail")
    require(w[77:96] == (0xe4914004, 0xe1d150b0, *body(2), RET), "6-byte tail")
    require(w[96:107] == (0xe0d140b2, 0xe5d1b000, *body(1), RET), "3-byte tail")
    require(w[107:119] == (0xe4d14001, 0xe4d15001, 0xe4d1b001, *body(1, True)),
            "bytewise prefix")
    branch(w, 119, 0x1a, 6)
    require(w[120] == RET, "last bytewise return")
    # Walk the checked branches separately from the closed form. All
    # halfword/word reads must be aligned, even for a one-triple input.
    for alignment in range(4):
        for n in range(1, 257):
            pos, count, cost = 0, n, 6
            while count and (alignment+pos) & 3:
                cost += (8-6)+(120-107)
                pos += 3
                count -= 1
            if count:
                require((pos+alignment) % 4 == 0, "unaligned LDM")
                cost += 10-6
                count -= 4
                while count >= 0:
                    cost += 45-10
                    pos += 12
                    count -= 4
                count += 4
                cost += 47-45
                if count:
                    cost += (0, (49-47)+(106-96), (50-47)+(95-77), (50-47)+(76-50))[count]
                    pos += (0, 2+1, 4+2, 8+1)[count]
            require(pos == 3*n and cost+1 == table_cost(n, alignment), "cursor or cost")
    return 4*256


def fixtures():
    from pairs512_review import p4, prefix_program
    from rival_review_iv import center
    totals = defaultdict(Counter)
    margin, first = [], []
    with (ROOT/"results/row-order/pairs512/cases.csv").open() as f:
        cases = list(DictReader(f))
    for c in cases:
        name, m = c["case"], int(c["m"])
        frame = (ROOT/"build/row-groups-inputs"/(name+".pmm1")).read_bytes()
        at = 64+128*m+512+((16*m+31) & ~31)
        recipe = frame[at:at+1088]
        require(sha256(recipe).hexdigest() == c["recipe_sha"], "dictionary identity")
        before, _, extra = unpack_from("<IIH", recipe)
        d, _, rows, masks = center(frame, c)
        require(sum(map(len, rows)) == before and (not extra or d == 127), "old dictionary")
        edges = [(x+1, y+1) for x, y in iter_unpack("BB", recipe[10:10+2*extra])]
        program, final = prefix_program(rows, edges)
        n = len(program)
        # Compute the right-hand value of each additional sum twice:
        # once using the in-place table, once using the original columns.
        origin = int.from_bytes(recipe[546:562], "little")
        end = 64+128*m
        right = list(iter_unpack("<4b", frame[end:end+512]))

        def value(mask):
            out = [0]*4
            while mask:
                j = (mask & -mask).bit_length()-1
                mask &= mask-1
                for lane, v in enumerate(right[j]):
                    out[lane] += -v if origin >> j & 1 else v
            return tuple(out)

        table = [None]+[value(mask) for mask in masks]
        # Reapply the same physical writes with one bit in each byte.
        # Subtracting a live match costs exactly one term in that row.
        columns = [bytearray(m) for _ in range(256)]
        for i, row in enumerate(rows):
            for j in row:
                columns[j][i] = 1
        live = [int.from_bytes(v, "little") for v in columns]
        lengths = sum(live)
        old, old_bytes = p4(lengths.to_bytes(m, "little"))
        scans, written = [old], set()
        used = old_bytes
        for x, y, z in program:
            require(1 <= x < y < 256 and 1 <= z < 256 and not written.intersection((x, y, z)),
                    "old source or recycled output reused")
            a, b = masks[x-1], masks[y-1]
            table[z] = tuple(l+r for l, r in zip(table[x], table[y], strict=True))
            require(not a & b and table[z] == value(a | b) and
                    all(-32768 <= v < 32768 for v in table[z]), "table replacement")
            both = live[x] & live[y]
            live[x] ^= both
            live[y] ^= both
            require(both and not live[z], "discarded live value")
            live[z] = both
            written.add(z)
            lengths -= both
            scan, used = p4(lengths.to_bytes(m, "little"))
            scans.append(scan)
        digits = bytes.maketrans(b"\x00\x01", b"01")
        require(lengths == sum(live) and
                all(int(v.to_bytes(m, "little").translate(digits)[::-1], 2) == mask
                    for v, mask in zip(live, final, strict=True)), "physical row sets")
        costs = [v+table_cost(i) for i, v in enumerate(scans)]
        if n:
            margin.append((min(costs[:-1])-costs[-1], name))
            first.append((costs[0]-costs[-1], name))
        group = c["band"]
        if group.startswith("piece"):
            group = "piece"
        elif group not in ("public", "columns"):
            group = "held"
        for band in ("all", group):
            totals[band].update(cases=1, positive=int(n > 0), triples=n,
                                alias=sum(z in (x, y) for x, y, z in program),
                                table=table_cost(n), scan=scans[-1], old=old,
                                skew1=table_cost(n, 1), skew2=table_cost(n, 2),
                                skew3=table_cost(n, 3), scalar=13*n+4*int(n > 0),
                                gain=old-costs[-1], extra_B=(3*n+3) & ~3,
                                old_stream=old_bytes, new_stream=used,
                                changed=int(costs.index(min(costs)) != n))
    s = totals["all"]
    require((s["cases"], s["positive"], s["triples"], s["scan"], s["old"]) ==
            (42, 27, 1211, 12301988, 12754206), "prefix roster drift")
    for band in ("public", "columns", "piece", "held", "all"):
        print(band, dict(totals[band]))
    print("minimum margin over a shorter prefix", min(margin), "over no update", min(first))


def verify(elf):
    address, words = linked_words(elf, "reclaimTableARM")
    print(elf, hex(address), 4*len(words), "bytes", check(words), "length/alignment cases")


if __name__ == "__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("elf", type=Path, nargs="*")
    cli.add_argument("--fixtures", action="store_true")
    args = cli.parse_args()
    if not args.elf:
        words = assemble(TABLE)
        print(TABLE.name, 4*len(words), "bytes", check(words), "length/alignment cases")
    for path in args.elf:
        verify(path)
    if args.fixtures:
        fixtures()
