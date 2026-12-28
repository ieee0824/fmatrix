"""A32 arithmetic, joint endpoint constraints and exact scan costs."""
from argparse import ArgumentParser
from itertools import accumulate
from pathlib import Path
from struct import pack

from sign_passes import alphabet
from trit_signs import LANE, SOURCE, execute, make, require

WIDTH = (7,7,6,6,6)
COL = tuple(accumulate(WIDTH,initial=0))
SIGNS = {w:alphabet(w) for w in (6,7)}
RANK = {w:{s:i for i,s in enumerate(v)} for w,v in SIGNS.items()}


def encode(rows):
    stream = bytearray()
    for offset in range(0,128,32):
        for row in rows:
            require(len(row)==128, "width")
            word = 0
            for g, w in enumerate(WIDTH):
                rank = RANK[w][row[offset+COL[g]:offset+COL[g+1]]]
                if g%2==0:
                    rank = (1<<w)-1-rank
                word |= rank << COL[g]
            stream.extend(pack("<I",word))
    return stream


def end_table(b, joined):
    tables = []
    for j, width in enumerate(WIDTH):
        block = b[96+COL[j]:96+COL[j+1]]
        tables.append([[sum(s*r[k] for r,s in zip(block,signs)) for k in LANE]
                       for signs in SIGNS[width]])
    if joined:
        for g in (1,3):
            for k in range(4):
                c = tables[g-1][-1][k]-tables[g][0][k]
                for t in tables[g]:
                    t[k] += c
                for t in tables[4]:
                    t[k] -= c
            require(tables[g][0]==tables[g-1][-1],"shared slot")
            tables[g].pop(0)
    return b"".join(pack("<4h",*t) for q in tables for t in q)


def builders(words):
    # First load of three inputs through the final advance by six inputs.
    starts = [i for i,v in enumerate(words) if v==0xe8910054]
    stops = [i for i,v in enumerate(words) if v==0xe2811018]
    require(len(starts)==5 and len(stops)==3, "builder markers")
    return set(range(starts[0],stops[-1]+1))


def price(m, mode):
    require(m > 0 and 0 <= mode < 6, "shape or schedule")
    joined = mode >= 3
    # Four sweeps, each with two 128-entry builders and three of size 64.
    # Joining the pairs changes the constants once per sweep.
    right = 4*(1496 if joined else 1474)
    pair, quad = (m+1)//2, (m+3)//4
    scan = (116 + 113*m,
            135 + 105*m + 8*pair,
            139 + 101*m + 8*pair,
            116 + 101*m,
            135 + 93*m + 8*pair,
            138 + 93*m + 8*quad + 8*min(2, (m-1) % 4))[mode]
    return dict(left=16*m, table=8*(446 if joined else 448), a_read=16*m,
                b_read=1328, table_read=20*8*m, table_write=4*448*8,
                read=24*m, write=40*m, frame=32, right=right, scan=scan,
                total=right+scan, stack_read=196+64*joined, stack_write=52+64*joined)


def edge_rows():
    rows = [(-1,)*128, (1,)*128]
    for i in range(130):
        row = []
        for g, w in enumerate(WIDTH*4):
            mask = (1 << w)-1
            rank = mask*((i+g) & 1) if i < 2 else (i-2+19*g) & mask
            row.extend(SIGNS[w][rank])
        rows.append(tuple(row))
    return rows


def check(words):
    require(COL[-1] == 32, "cover")
    build, seen = builders(words), set()
    rows = edge_rows()
    for m in (*range(1, 9), 17, 132):
        c = make("seams", "test", rows[:m], 930+m)
        wire = encode(c.rows)
        for mode in range(6):
            cost = price(m, mode)
            require(len(wire) == cost["left"], "wire length")
            seen |= execute(words, build, c, mode, wire, end_table(c.b, mode >= 3), cost)
    require(seen == set(range(len(words))), "unvisited positions")
    print("checked", len(words), "A32 positions, all ranks and residues modulo four")


if __name__ == "__main__":
    from four512_words import assemble, linked_words
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("elf", nargs="*")
    args = parser.parse_args()
    if args.elf:
        for elf in args.elf:
            check(linked_words(Path(elf), "signSeamsARM")[1])
    else:
        check(assemble(SOURCE.with_name("sign_seams_arm.s")))
