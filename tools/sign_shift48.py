"""Audit the 48+48+32 sign ranks and delayed translation in the ARMv6 kernel."""
from argparse import ArgumentParser
from pathlib import Path
from struct import pack

from sign_bytepasses import loop
from sign_passes import alphabet
from trit_signs import LANE, SOURCE, execute, make, require

WORDS = {n:alphabet(n) for n in (6,7)}
RANKS = {n:{x:i for i,x in enumerate(WORDS[n])} for n in WORDS}


WIDTH = (6,)*16 + (7,7,6,6,6)


def encode(rows):
    data, tail = bytearray(), bytearray()
    for row in rows:
        col = 0
        def rank(n, j):
            nonlocal col
            r = RANKS[n][tuple(row[col:col+n])]
            col += n
            return r if j%2 else (1<<n)-1-r

        high = []
        for turn in range(2):
            x = sum(rank(6,j)<<(6*j) for j in range(8))
            lo = x & 0xffffffff
            data += pack("<I",((lo<<3)&0xffffffff)|(lo>>29))
            high.append(x>>32)
        data += pack("<2H",*high)
        pos = value = 0
        for j,n in enumerate(WIDTH[16:]):
            value |= rank(n,j)<<pos
            pos += n
        tail += pack("<I",value)
        require(col==128 and pos==32,"rank widths")
    return bytes(data+tail)


def table(b):
    # Signed sums at all 508 slots, independent of the recurrence.
    cells = [None]*508
    fix = [0]*4
    col = 0
    for widths in (WIDTH[:8],WIDTH[8:16],WIDTH[16:]):
        turn = []
        for j,n in enumerate(widths):
            block = b[col:col+n]
            col += n
            items = [[sum(x*r[k] for x,r in zip(bits,block,strict=True))
                      for k in LANE] for bits in WORDS[n]]
            if j%2:
                prev = turn.pop()
                for k in range(4):
                    shift = prev[k]-items[0][k]
                    fix[k] -= shift
                    for value in items:
                        value[k] += shift
                require(prev==items[0],"joint")
            if j==4 and len(widths)==5:
                for value in items:
                    for k in range(4):
                        value[k]+=fix[k]
            turn += items
        require(len(turn)==(508 if len(widths)==8 else 446),"turn size")
        cells[:len(turn)]=turn
    require(col==128,"full span")
    return b"".join(pack("<4h",*x) for x in cells)


def builders(words):
    starts = [i for i,x in enumerate(words) if x==0xe8910054]
    ends = [i for i,x in enumerate(words) if x in (0xe2811018,0xe281101c)]
    spans = [b-a+1 for a,b in zip(starts,ends,strict=True)]
    require(spans==[215,226]*4+[410,421,215,226,219],f"Gray builder spans {spans}")
    return {i for a,b in zip(starts,ends) for i in range(a,b+1)}


def price(m):
    right = 9*(215+226)+410+421+219
    scan = 81+100*m+3*loop(m)+2*((m+3)//4)
    return dict(left=16*m,table=4064,read=16*m,write=32*m,
        table_read=168*m,table_write=11776,stack_read=172+8*((m+3)//4),stack_write=116,
        frame=24,a_read=16*m,b_read=1164,right=right,scan=scan,total=right+scan)


def check(words):
    rows = [(-1,)*128,(1,)*128]
    widths = WIDTH
    for q in range(256):
        rows.append(sum((WORDS[w][(q+19*i)%(1<<w)] for i,w in enumerate(widths)),()))
    build = builders(words)
    covered = set()
    for m in (1,2,3,4,5,6,7,8,257,258):
        c=make("signshift48","test",rows[:m],2083+m)
        wire, last = encode(c.rows),table(c.b)
        for phase in (0,1):
            covered |= execute(words,build,c,0,wire,last,price(m),phase=phase)
    require(covered==set(range(len(words))), "unvisited positions")
    print("checked 20 products and all",len(words),"A32 positions")


if __name__=="__main__":
    from four512_words import assemble,linked_words
    ap=ArgumentParser(description=__doc__)
    ap.add_argument("elf",nargs="*")
    args=ap.parse_args()
    if args.elf:
        for elf in args.elf:
            check(linked_words(Path(elf),"signShift48ARM")[1])
    else:
        check(assemble(SOURCE.with_name("sign_shift48_arm.s")))
