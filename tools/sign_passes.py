"""Check the two-pass Gray streams, ARM positions, memory and exact costs."""
from argparse import ArgumentParser
from itertools import accumulate
from pathlib import Path
from struct import pack

from trit_signs import LANE, SOURCE, builders, execute, make, require

WIDTH = (5, 5, 5, 5, 6, 6) * 2
COL = tuple(accumulate(WIDTH, initial=0))
BASE = tuple(accumulate((1 << w for w in WIDTH), initial=0))
ORDER = tuple(range(0, 12, 2)) + tuple(range(11, 0, -2))


def alphabet(w):
    # Reflect the previous sequence and prepend the sign of the high bit.
    words = [()]
    for _ in range(w):
        words = [p+(-1,) for p in words] + [p+(1,) for p in reversed(words)]
    return words


SIGNS = {w: alphabet(w) for w in (5, 6)}
RANK = {w: {p: i for i, p in enumerate(a)} for w, a in SIGNS.items()}


def price(m, mode):
    require(mode in range(4) and 0 < m <= 4096, "shape")
    left = (16 if mode < 2 else 24)*m
    # Each block has four five-bit builders followed by two six-bit
    # builders. The non-builder overhead includes setting up both passes.
    right = 4*(4*119 + 2*218)
    scan = 75 + (63+70)*m if mode < 2 else 77 + (52+59)*m
    return dict(left=left, table=4096, a_read=left, b_read=512+4*(16*3+8*7),
                table_read=24*8*m, table_write=8192, read=8*m, write=24*m,
                right=right, scan=scan, total=right+scan, stack_read=180, stack_write=52)


def encode(rows, mode):
    data = []
    for off in (0, 64):
        cursor = 32
        body = []
        for row in rows:
            require(len(row) == 128, "width")
            ranks = [RANK[w][row[off+COL[j]:off+COL[j+1]]] for j, w in enumerate(WIDTH)]
            if mode < 2:
                body.append(pack("<Q", sum(q << COL[j] for j, q in enumerate(ranks))))
            else:
                steps = []
                for j in ORDER:
                    slot = BASE[j]+ranks[j]
                    steps.append(abs(slot-cursor))
                    cursor = slot
                body.append(bytes(steps))
        data.append(body)
    rows = data if mode % 2 else zip(*data)
    return b"".join(piece for pieces in rows for piece in pieces)


def final_table(b):
    table = bytearray()
    for j, w in enumerate(WIDTH):
        block = b[64+COL[j]:64+COL[j+1]]
        for signs in SIGNS[w]:
            table.extend(pack("<4h", *(sum(s*r[k] for r, s in zip(block, signs)) for k in LANE)))
    require(len(table) == 4096, "table")
    return table


def check(words):
    require(COL[-1] == 64 and BASE[-1] == 512, "cover")
    # Include the boundary between consecutive rows, and every possible
    # initial move. The symbol table itself fixes the direction of travel.
    peak = 0
    for j, g in enumerate(ORDER):
        p = ORDER[j-1]
        sign = 1 if 1 <= j <= 6 else -1
        previous = list(range(BASE[p], BASE[p+1]))
        if j == 0:
            previous.append(32)
        for x in previous:
            for y in range(BASE[g], BASE[g+1]):
                d = sign*(y-x)
                require(1 <= d <= 191, "directed displacement")
                peak = max(peak, d)
    rows = [(-1,)*128, (1,)*128]
    for i in range(130):
        values = []
        for g, w in enumerate(WIDTH*2):
            mask = (1 << w)-1
            q = mask*((i+g) & 1) if i < 2 else (i-2+19*g) & mask
            values.extend(SIGNS[w][q])
        rows.append(tuple(values))
    build, seen = builders(words, [119, 218]), set()
    for m in (1, 2, 3, 132):
        c = make("passes", "test", rows[:m], 914+m)
        for mode in range(4):
            wire = encode(c.rows, mode)
            cost = price(m, mode)
            require(len(wire) == cost["left"], "wire length")
            seen |= execute(words, build, c, mode, wire, final_table(c.b), cost)
    require(seen == set(range(len(words))), "unvisited positions")
    print("checked", len(words), "A32 positions, maximum displacement", peak)


if __name__ == "__main__":
    from four512_words import assemble, linked_words
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("elf", nargs="*")
    args = parser.parse_args()
    if args.elf:
        for elf in args.elf:
            check(linked_words(Path(elf), "signPassesARM")[1])
    else:
        check(assemble(SOURCE.with_name("sign_passes_arm.s")))
