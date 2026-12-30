"""Audit the three private words and shared tail in the ARMv6 kernel."""
from argparse import ArgumentParser
from pathlib import Path
from struct import pack

from sign_bytepasses import loop
from sign_passes import alphabet
from trit_signs import LANE, SOURCE, execute, make, require

WORDS = {n:alphabet(n) for n in (6,7)}
RANKS = {n:{x:i for i,x in enumerate(WORDS[n])} for n in WORDS}


def encode(rows):
    data = bytearray()
    for row in rows:
        col = shared = 0
        for turn in range(3):
            value = pos = 0
            for j in range(7):
                n = 7 if j==0 and turn<2 else 6
                x = RANKS[n][tuple(row[col:col+n])]
                if j in (0,2,4):
                    x = (1<<n)-1-x
                value |= x<<pos
                pos += n
                col += n
            head = value & 0xffffffff
            data += pack("<I", ((head<<3)&0xffffffff) | (head>>29))
            shared |= (value>>32)<<(11*turn)
        require(col==128 and shared<1<<32, "rank span")
        data += pack("<I",shared)
    return bytes(data)


def table(b):
    # Build each table directly from signed sums, then translate
    # once. The unused tail after pass three contains pass two data.
    cells = [None]*509
    for turn in range(3):
        groups = []
        col = 43*turn
        for j in range(7):
            n = 7 if j==0 and turn<2 else 6
            groups.append([[sum(sign*v[k] for sign,v in zip(s,b[col:col+n]))
                            for k in LANE] for s in WORDS[n]])
            col += n
        for j in (0,2,4):
            for k in range(4):
                delta = groups[j][-1][k]-groups[j+1][0][k]
                for v in groups[j+1]:
                    v[k] += delta
                for v in groups[-1]:
                    v[k] -= delta
        target = []
        for j in (0,1,6,2,3,4,5):
            if j in (1,3,5):
                require(target.pop()==groups[j][0],"shared slot")
            target += groups[j]
        require(len(target)==(445 if turn==2 else 509),"table span")
        cells[:len(target)]=target
    return b"".join(pack("<4h",*v) for v in cells)


def builders(words):
    starts = [i for i,x in enumerate(words) if x==0xe8910054]
    ends = [i for i,x in enumerate(words) if x in (0xe2811018,0xe281101c)]
    spans = [b-a+1 for a,b in zip(starts,ends,strict=True)]
    require(spans==[410,215,222,215,222,215,222,227],"Gray builder spans")
    return {i for a,b in zip(starts,ends) for i in range(a,b+1)}


def price(m):
    right = 2*410+215+3*(3*222+2*215+227)
    scan = 104+108*m+3*loop(m)
    return dict(left=16*m,table=4072,read=16*m,write=32*m,
        table_read=168*m,table_write=11776,stack_read=160,stack_write=100,
        frame=36,a_read=24*m,b_read=1164,right=right,scan=scan,total=right+scan)


def check(words):
    rows = [(-1,)*128,(1,)*128]
    widths = ([7]+[6]*6)*2+[6]*7
    for q in range(256):
        rows.append(sum((WORDS[w][(q+19*i)%(1<<w)] for i,w in enumerate(widths)),()))
    build = builders(words)
    covered = set()
    for m in (1,2,3,4,5,6,7,8,257,258):
        c=make("signtrifold","test",rows[:m],1911+m)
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
            check(linked_words(Path(elf),"signTrifoldARM")[1])
    else:
        check(assemble(SOURCE.with_name("sign_trifold_arm.s")))
