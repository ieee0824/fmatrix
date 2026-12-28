"""Check the P4 scan with P3 Top short words. No guest execution."""
from argparse import ArgumentParser
from collections import Counter, defaultdict
from csv import DictReader
from hashlib import sha256
from pathlib import Path
from struct import iter_unpack, unpack_from

from armprobe.report import require
from four512_words import (COUNT, GET, IDS, LOAD, PROMOTE, READ, RET, ROOT, SAVE, SOURCE, SUM,
                           assemble, check as check_four, check_counts, linked_words, target)
from reclaim_table_words import table_cost


FOURTOP = SOURCE.with_name("fourtop_arm.s")
MID, TOP = 0xe0035324, 0xe0805a24


def check(code, reference):
    require(check_four(reference) == 129, "P4 reference")
    short = reference.index(0xe3540080)
    require(code[:short+1] == reference[:short+1], "changed setup or 4..128")
    zero = target(code, short+1, 0x2a)
    old_zero = target(reference, short+1, 0x2a)
    require(code[short+2:short+5] == reference[short+2:short+5], "guard or PC")
    three, two, one = [target(code, short+5+i, 0xea) for i in range(3)]
    old_three, old_two = [target(reference, short+5+i, 0xea) for i in range(2)]
    require(three == old_three and code[three:two] == reference[old_three:old_two], "3-item path")

    def more(start):
        require(code[start] == 0xe29cc0ff and target(code, start+1, 0x1a) == 9 and
                code[start+2:start+4] == (0xe2800a01, 0xe151000b) and
                target(code, start+4, 0x1a) == 8 and code[start+5] == RET, "next group")

    for t, start, end in ((2, two, one), (1, one, zero)):
        head = (IDS[0], GET, MID, *SUM) if t == 2 else (MID,)
        row = (LOAD, READ, *head, GET, TOP, *SUM, *PROMOTE, SAVE[1], COUNT)
        p = start + len(row)
        require(code[start:p] == row and target(code, p, 0x5a) == start, "short loop")
        require(p+1-start == 10+4*t and p+7 == end, "row price or placement")
        more(p+1)
    require(code[zero:zero+11] == reference[old_zero:old_zero+11], "0-item or invalid path")
    more(zero+11)
    require(code[zero+17:] == (RET,) and target(code, zero, 0x8a) == zero+17, "invalid exit")
    require(len(code)+3 == len(reference), "unexpected literal or padding")
    return 129


def check_words():
    # The data-dependent fields do not overlap, so vary the position
    # independently of all 255**2 choices of the two positive selectors.
    for pos in range(256):
        word = (pos << 24) | (255 << 9) | 255
        require((word >> 20) == pos*16, "row position leaked")
    for x in range(256):
        for y in range(1, 256):
            word = (255 << 24) | (y << 9) | x
            require((word << 3) & 2040 == x*8 and (word >> 6) & 2040 == y*8 and
                    (word >> 20) == 255*16, "short selectors, including 1-item x=0")


def scan_cost(lengths):
    from pairs512_review import p4
    old, size = p4(lengths)
    n1, n2 = lengths.count(1), lengths.count(2)
    return old-n1-2*n2, size+2*n1+n2


def prefix_prices(widths, program, result):
    """The final bitset of a new output is its unchanged set of users."""
    m = len(widths)
    price = [scan_cost(widths)[0]]
    packed = int.from_bytes(widths, "little")
    digit = bytes.maketrans(b"01", b"\x00\x01")
    written = set()
    for n, (x, y, z) in enumerate(program, 1):
        require(not written.intersection((x, y, z)), "later use of an assigned slot")
        written.add(z)
        hits = format(result[z], f"0{m}b").encode().translate(digit)
        packed -= int.from_bytes(hits, "big")
        widths = packed.to_bytes(m, "little")
        require(max(widths) <= 128, "invalid prefix row")
        price.append(scan_cost(widths)[0]+table_cost(n))
    return widths, price


def fixtures():
    from arbored_pairs_rival import row_lengths
    from pairs512_review import contrast, p4, prefix_program
    from rival_review_iv import center
    totals = defaultdict(Counter)
    margins, first = [], []
    with (ROOT/"results/row-order/pairs512/cases.csv").open() as f:
        cases = list(DictReader(f))
    require(len(cases) == 42, "case count")
    for c in cases:
        name, m = c["case"], int(c["m"])
        frame = (ROOT/"build/row-groups-inputs"/(name+".pmm1")).read_bytes()
        at = 64+128*m+512+((16*m+31) & ~31)
        recipe = frame[at:at+1088]
        require(sha256(recipe).hexdigest() == c["recipe_sha"], "dictionary identity")
        before, _, extra = unpack_from("<IIH", recipe)
        d, _, rows, _ = center(frame, c)
        require(sum(map(len, rows)) == before and (not extra or d == 127), "old dictionary")
        edges = [(x+1, y+1) for x, y in iter_unpack("BB", recipe[10:10+2*extra])]
        program, result = prefix_program(rows, edges)
        band = c["band"]
        if band.startswith("piece"):
            band = "piece"
        elif band not in ("public", "columns"):
            band = "held"
        initial = bytes(map(len, rows))
        final, prices = prefix_prices(initial, program, result)
        require(final == row_lengths(result, m)[::-1], "recovered prefix widths")
        if program:
            margins.append((min(prices[:-1])-prices[-1], name))
            first.append((prices[0]-prices[-1], name))
        for mode, n, widths in (("old", 0, initial), ("prefix", len(program), final)):
            four, four_bytes = p4(widths)
            top, top_bytes = scan_cost(widths)
            x = contrast(widths)
            p3, p3_bytes = four+x["delta"]-x["short_top"], x["p3_payload"]
            require(p3-top == 1+7*x["G3"]+6*x["G4"]+x["read"] >= 1 and
                    p3_bytes-top_bytes == 4*x["read"]+widths.count(3) >= 0, "P3 Top comparison")
            if mode == "prefix" and band == "piece":
                require(set(widths) <= {1, 2} and p3-top == 1 and p3_bytes == top_bytes, "piece control")
            prefix = (18+2*d+3*n+3) & ~3
            for group in (band, "all"):
                totals[mode, group].update(cases=1, n1=widths.count(1), n2=widths.count(2),
                                           four=four, fourtop=top, p3top=p3, table=table_cost(n),
                                           four_B=prefix+four_bytes, fourtop_B=prefix+top_bytes,
                                           p3top_B=prefix+p3_bytes)
    for key, values in totals.items():
        print(*key, dict(values))
    print("minimum margin over a shorter prefix", min(margins), "over no update", min(first))


def verify(elf):
    address, words = linked_words(elf, "pairsFourTopARM")
    print(elf, hex(address), 4*len(words), "bytes", check(words, assemble()), "valid widths")


if __name__ == "__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("elf", type=Path, nargs="*")
    cli.add_argument("--fixtures", action="store_true")
    args = cli.parse_args()
    check_counts()
    check_words()
    if not args.elf:
        code = assemble(FOURTOP)
        print(FOURTOP.name, len(code)*4, "bytes", check(code, assemble()), "valid widths")
    for path in args.elf:
        verify(path)
    if args.fixtures:
        fixtures()
