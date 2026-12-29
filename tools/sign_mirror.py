"""Check conditional signed halfword additions and full-width reflected tables."""
from argparse import ArgumentParser
from pathlib import Path
from struct import pack

from sign_bytepasses import SIGNS, loop
from trit_signs import LANE, SOURCE, execute, make, require

HALF = SIGNS[:128]
RANK = {w:i for i,w in enumerate(HALF)}
for i, word in enumerate(HALF):
    RANK[tuple(-s for s in word)] = 128+i


def encode(rows):
    return bytes(RANK[tuple(row[t:t+8])] for col in range(0,128,32)
                 for row in rows for t in range(col,col+32,8))


def table(b):
    def slot(col, s):
        return pack("<4h", *(sum(v*r[k] for v,r in zip(s,b[col:col+8])) for k in LANE))
    return b"".join(slot(col,s) for col in range(96,128,8) for s in HALF)


def builders(words):
    heads = [i for i,x in enumerate(words) if x==0xe8910054]
    ends = [i for i,x in enumerate(words) if x==0xe2811020]
    require(len(heads)==len(ends)==1 and ends[0]-heads[0]+1==413, "mirror table span")
    return set(range(heads[0],ends[0]+1))

def price(m):
    right = 413*16
    scan = 190 + 133*m + 4*loop(m)
    return dict(left=16*m, table=4096, read=24*m, write=40*m,
                table_read=128*m, table_write=16384, stack_read=200, stack_write=68,
                a_read=16*m, b_read=1472, right=right, scan=scan, total=right+scan)


def check(words):
    require(len(RANK)==256 and all(w[-1]==-1 for w in HALF),"reflection")
    covered = set()
    build = builders(words)
    rows = [(-1,)*128, (1,)*128]
    for i in range(256):
        rows.append(sum((SIGNS[(i+31*g)%256] for g in range(16)), ()))
    checks = 0
    for m in (1,2,3,4,5,6,7,8,257,258):
        c = make("signmirror","test",rows[:m],990+m)
        for phase in (0,1):
            covered |= execute(words,build,c,0,encode(c.rows),table(c.b),price(m),phase=phase)
            checks += 1
    require(covered==set(range(len(words))), "unvisited positions")
    print("checked",checks,"products and all",len(words),"A32 positions")


if __name__=="__main__":
    from four512_words import assemble, linked_words
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("elf", nargs="*")
    args = parser.parse_args()
    if args.elf:
        for elf in args.elf:
            check(linked_words(Path(elf),"signMirrorARM")[1])
    else:
        check(assemble(SOURCE.with_name("sign_mirror_arm.s")))
