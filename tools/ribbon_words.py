"""Verify all signed-byte jump destinations against the linked ARM code."""
from argparse import ArgumentParser
from pathlib import Path
from subprocess import check_output

from armprobe.report import require
from quad_words import END, GET, HIDE, IDS, SUB, SUM, TAIL

RET = 0xe49df008
BIAS = 0xe89e0300
PROMOTE = END[:4]
WRITE = END[4]
CMP = END[5]
WORD = 0xe49b4004


def target(w,pos):
    disp = w[pos] & 0xffffff
    if disp&0x800000:
        disp -= 0x1000000
    dest = pos+2+disp
    require(0<=dest<len(w),"branch outside symbol")
    return dest


def check(w):
    require(w[:13]==(0xe52de008,0xe59d000c,0xe59db010,0xe59d2014,0xe59de018,0xe59d101c,
                     0xe081100b,0xe3a030ff,0xe1a03183,0xe171c0d1,BIAS,SUB,0xba000012),"header")
    loop = 13
    dispatch = loop+len(HIDE)+1
    require(w[loop:dispatch-1]==HIDE and w[dispatch-1:dispatch+1]==(0xe08cc10c,0xe04ff10c),"scan loop")
    def consume(i,*words):
        require(w[i:i+len(words)]==words,f"wrong instructions at +{4*i} {w[i]:08x}")
        return i+len(words)
    def end(i):
        j = consume(i,CMP)
        require(w[j]>>24==0x1a and target(w,j)==9,"incorrect row backedge")
        consume(j+1,RET)
    normal = dispatch+2+5*4
    for n in range(128):
        dest = dispatch+2+5*(4-n%4)
        consume(dest,*(TAIL*(n%4)))
        require(dest+5*(n%4)==normal,"suffix")
    end(consume(normal,*PROMOTE,WRITE))
    require(dispatch+2+5*5==normal+5,"unused -1 header falls at the loop test")
    entries = set()
    for h in range(2,129):
        i = dispatch+2+5*(4+h)
        count = 34<=h<=42
        if h<=33:
            width,rows = 1+(h-2)//4,1+(h-2)%4
        elif count:
            width,rows = h-34,1
            i = consume(i,0xe571c001)
        else:
            width,rows = 1+(h-43)//2,2+2*((h-43)%2)
            if width>8 or width%4==0 or width*rows%4:
                consume(i,RET,0,0,0,0)
                continue
        require(w[i]>>24==0xea,"not an unconditioned branch")
        p = target(w,i)
        require(p>=dispatch+2+5*133 and p not in entries,"entry overlaps table")
        entries.add(p)
        j = p
        index = 0
        for row in range(rows):
            if row:
                j = consume(j,BIAS)
            complete = width if h>=43 else width//4*4
            left = complete
            while left:
                a = index%4
                if not a:
                    j = consume(j,WORD)
                length = min(4-a,left)
                j = consume(j,IDS[a],GET)
                for ident in IDS[a+1:a+length]:
                    j = consume(j,ident,*SUM,GET)
                j = consume(j,*SUM)
                left -= length
                index += length
            j = consume(j,*(TAIL*(width-complete)),*PROMOTE,WRITE)
        require(index%4==0,"word remainder")
        if count:
            j = consume(j,0xe25cc001)
            require(w[j]>>24==0x1a and target(w,j)==j-2,"repeat backedge")
            j += 1
        end(j)
    require(len(entries)==49,"reachable entry count")
    return len(entries)


def verify(elf):
    lines = check_output(["go","tool","objdump","-s","indexpanel[.]ribbonRowsARM$",str(elf)],text=True)
    data = [s.split() for s in lines.splitlines() if s.strip() and not s.startswith("TEXT")]
    addr = [int(r[1],16) for r in data]
    require(addr and addr==list(range(addr[0],addr[0]+4*len(addr),4)),"instruction gaps")
    words = tuple(int(r[2],16) for r in data)
    print(elf,hex(addr[0]),len(words)*4,"bytes",check(words),"special headers")


if __name__=="__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("elf",type=Path,nargs="+")
    for f in cli.parse_args().elf:
        verify(f)
