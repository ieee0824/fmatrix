"""Audit the positionprobe P3 variant on PairsTop-format data.

No ELF path means assemble a listing. Optional ELF paths select the
linked pairsRotate3ARM symbol. The checks do not run a guest.
"""
from argparse import ArgumentParser
from pathlib import Path

from armprobe.report import require
from four512_words import (COUNT, GET, LOAD, POS, PROMOTE, READ, RET, SAVE, SOURCE,
                           SUM, assemble, linked_words, target)
from rotate512_words import ROT, COND_ROT, check_rotation, entry_registers

ROT3 = SOURCE.with_name("rotate3_512_arm.s")
LOW, MID, HIGH = 0xe0035184, 0xe0035324, 0xe00357a4
EXTRACT = (LOW, MID, HIGH)
TOP = 0xe0805a24


def check(code):
    p = 0

    def take(*words):
        nonlocal p
        require(code[p:p+len(words)]==words,f"word mismatch at +{4*p:#x}")
        p += len(words)

    def branch(op):
        nonlocal p
        x = target(code,p,op)
        require(0<=x<len(code),"branch outside symbol")
        p += 1
        return x

    def end(long=False):
        if long:
            take(0xe28ccaff,0xe1b0c62c)
        else:
            take(0xe29cc0ff)
        require(branch(0x1a)==group,"group backedge")
        take(0xe2800a01,0xe151000b)
        require(branch(0x1a)==tile,"tile backedge")
        take(RET)

    take(0xe52de008,0xe59d000c,0xe59db010,0xe59d2014,0xe59d1018,
         0xe081100b,0xe3a03c02,0xe2433001,0xe1a03183)
    tile = p
    take(0xe571c001)
    group = p
    take(0xe5714001,POS,0xe18cc405,0xe35400a9)
    short = branch(0x2a)
    take(0xe2046003,0xe3540000,0x13560003)
    bad = branch(0x0a)
    start = p
    # R7 holds D3, R5 holds the first table offset from ROT.
    take(0xe3c45003,0xe0857085,0xe0855107,0xe0857206,0xe0866186,
         0xe086c60c,0xe28cc01d,READ,LOAD,ROT)
    pc = p
    take(0xe08fe007,0xe1a0f00e)
    require(p-group+3==24 and tile+1==10 and group-tile+3==4, "regular controls")
    slots = {}
    for q in range(42):
        for r in range(3):
            if q or r:
                slots[4*q+r] = p
            take(GET)
            if r==2:
                take(READ,SUM[0],LOW,SUM[1])
            else:
                take(EXTRACT[r+1],*SUM)
    slots[168] = p
    for x in (MID,HIGH,POS):
        take(GET,x,*SUM)
    require(p-pc-2==558,"unrolled body size")
    take(*PROMOTE,*SAVE,0xe25cc601,0x549b4004,0x58920300,COND_ROT,0x51a0f00e)
    widths = set()
    for h,at in slots.items():
        q,r = divmod(h,4)
        t = 3*(42-q)+3-r
        widths.add(t)
        require(at==pc+2+13*q+4*r and code[at]==GET,"landing")
        for word in (0,0xffffffff,0x80a503f1):
            entry_registers(code,start,pc,h,word,9,at)
        row = code[at:p]
        require(row.count(GET)==t and row.count(READ)==(t-1)//3,"load counts")
        require([x for x in row if x in EXTRACT]==[EXTRACT[(r+j)%3] for j in range(1,t)],
                "slot order")
        require(len(row)==10+4*t+(t+2)//3,"cost per long row")
        require(all(row[j+1] not in SUM for j,x in enumerate(row) if x==GET),"load dependency")
        require(all(row[j+1] not in EXTRACT for j,x in enumerate(row) if x==READ),
                "direct next-word consumer")
    require(widths==set(range(3,129)),"long width coverage")
    end(True)
    require(p==short,"short branch")
    take(0xe35400ab)
    require(branch(0x8a)==bad,"high unused tags")
    zero = branch(0x0a)
    take(0xe35400aa)
    one = branch(0x0a)
    for t in (2,1):
        if t==1:
            require(p==one,"one-item header")
        at = p
        take(LOAD,READ)
        if t==2:
            take(LOW,GET,MID,*SUM)
        else:
            take(MID)
        take(GET,TOP,*SUM,*PROMOTE,SAVE[1],COUNT)
        require(branch(0x5a)==at and p-at==10+4*t,"short top body")
        end()
    require(p==zero,"empty group")
    take(LOAD,*PROMOTE)
    at = p
    take(POS,*SAVE,COUNT)
    require(branch(0x5a)==at and p-at==5,"empty loop")
    end()
    require(p==bad,"invalid group exit")
    take(RET)
    require(p==len(code),"unexpected suffix or literal pool")
    # Check the range selected by the three condition codes. Width 129
    # would jump into the unused slot at the start of the first block.
    codes = {4*(42-(t-1)//3)+2-(t-1)%3 for t in range(3,129)}
    require(set(slots)==codes=={h for h in range(169) if h and h%4!=3}, "invalid tag range")
    return len(widths)


def diagnostics(lengths):
    g = g0 = gs = 0
    for i in range(0,len(lengths),256):
        keys = set(lengths[i:i+256])
        g += len(keys)
        g0 += 0 in keys
        gs += len(keys&{1,2})
    m = len(lengths)
    short = lengths.count(1)+lengths.count(2)
    z = lengths.count(0)
    words = sum((t+2)//3 for t in lengths)
    body = 10+10*m-5*z+4*sum(lengths)+words-short+19*g-4*g0-7*gs+4*((m+255)//256)
    groups = g-g0-gs
    separated = sum(t-3-(t-3+2)//3 for t in lengths if t>=3)
    return body,body+5*groups,groups,m-short-z,separated


def fixtures():
    from extend_rival import lengths, select, survey
    from multi_origin_rival import raw_terms
    totals = dict(old=(0,)*5,top=(0,)*5)
    for count,(_,_,m,occ,_,_) in enumerate(raw_terms(),1):
        extra,_,_ = select(occ,survey(occ,11))
        for label,ids in (("old",occ),("top",extra)):
            data = diagnostics(lengths(ids,m))
            totals[label] = tuple(a+b for a,b in zip(totals[label],data))
            if count in (14,42):
                a,b,g,n,d = totals[label]
                print(count,label,"cases, scans",a,"to",b,"long groups",g,
                      "long rows",n,"direct dependencies separated",d)
    require(count==42,"incomplete corpus")


def verify(elf):
    address,words = linked_words(elf,"pairsRotate3ARM")
    print(elf,hex(address),len(words)*4,"bytes",check(words),"long entries")


if __name__=="__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("elf",type=Path,nargs="*")
    cli.add_argument("--fixtures",action="store_true")
    args = cli.parse_args()
    check_rotation()
    if not args.elf:
        words = assemble(ROT3)
        print(ROT3.name,len(words)*4,"bytes",check(words),"long entries")
    for path in args.elf:
        verify(path)
    if args.fixtures:
        fixtures()
