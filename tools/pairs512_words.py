"""Inspect the linked ARMv6 three-ID suffix and every indirect entry point."""
from argparse import ArgumentParser
from pathlib import Path

from armprobe.report import require
from four512_words import linked_words, target
from join512_words import BIAS, GET, WORD, SUM, READ_POS, INDEX, TOP, STORE, COUNT, check as check_four
from rival_review_iv import entry

LOW,MID,HIGH = 0xe0035184,0xe0035324,0xe00357a4
RET = 0xe49df008
PREFIX = (LOW,GET,*SUM,MID,GET,*SUM,HIGH,GET,WORD,*SUM)
FINAL = (LOW,GET,MID,*SUM,GET,HIGH,*SUM,GET,READ_POS,*SUM)


def check(code,upper,joined):
    p = 0

    def take(*words):
        nonlocal p
        require(code[p:p+len(words)]==words,f"word mismatch at {4*p:#x}")
        p += len(words)

    def branch(op):
        nonlocal p
        dest = target(code,p,op)
        p += 1
        return dest

    def more():
        take(0xe29cc0ff)
        require(branch(0x1a)==group,"next group")
        take(0xe2800a01,0xe151000b)
        require(branch(0x1a)==tile,"next tile")
        take(RET)

    take(0xe52de008,0xe59d000c,0xe59db010,0xe59d2014,0xe59d1018,0xe081100b,
         0xe3a03c02,0xe2433001,0xe1a03183)
    tile = p
    take(0xe571c001)
    group = p
    take(0xe5714001,0xe5715001,0xe18cc405,0xe35400a9)
    short = branch(0x2a)
    take(0xe2046003,0xe3540000,0x13560003)
    bad = branch(0x0a)
    take(0xe3c45003,0xe0857085,0xe0855107,0xe0855206,BIAS,WORD,0xe08fe005,0xe1a0f00e)
    head = p
    require(tile+1==10 and group-tile+3==4 and head-group+2==19,"fixed scan costs")
    take(*(42*PREFIX))
    last = p
    take(*FINAL,*STORE[:4],INDEX,STORE[4],COUNT,0x58920300,0x549b4004,0x51a0f00e)
    more()
    valid = {}
    for tag in range(169):
        r = tag&3
        if not tag or r==3:
            continue
        masked = tag&~3
        addr = head+(masked+4*(masked+2*masked)+16*r)//4
        require(head<=addr<=last and (addr-head)%13==4*r,"entry alignment")
        t = (last-addr+4*r)//13*3+3-r
        require(3<=t<=128 and entry(t,3)==tag and t not in valid,"width")
        require(code[addr]==(LOW,MID,HIGH)[r],"first ID")
        require(last-addr+len(FINAL)==4*t+(t+2)//3,"row cost")
        valid[t] = addr
    require(set(valid)==set(range(3,129)) and short==p,"suffix coverage")
    take(0xe35400ab)
    special = branch(0x8a)
    zero = branch(0x0a)
    take(0xe35400aa)
    one = branch(0x0a)
    for n in (2,1):
        first = p
        require(n==2 or first==one,"one entry")
        take(BIAS,WORD)
        if n==2:
            take(LOW if upper else MID,GET,MID if upper else HIGH,*SUM)
        else:
            take(MID if upper else HIGH)
        take(GET)
        take(*((TOP,) if upper else (0xe20450ff,INDEX)))
        take(*SUM,*STORE,COUNT)
        require(branch(0x5a)==first and p-first==11+4*n-int(upper),"short cost")
        more()
    require(p==zero,"empty entry")
    take(BIAS,*STORE[:4])
    start = p
    take(READ_POS,INDEX,STORE[4],COUNT)
    require(branch(0x5a)==start,"empty exit")
    more()
    require(bad==p,"invalid tag")
    take(RET)
    require(p==special,"special tag")
    if joined is None:
        take(RET)
        require(len(code)==p,"unexpected tail")
    else:
        check_four(code,joined)
    return len(valid)+3


def verify(elf):
    for name,upper,joined in (("Triple",False,None),("Top",True,None),("Join",True,False),("Save",True,True)):
        addr,code = linked_words(elf,"pairs"+name+"ARM")
        print(name,hex(addr),4*len(code),"bytes",check(code,upper,joined),"ordinary widths")


if __name__=="__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("elf",nargs="+",type=Path)
    for path in cli.parse_args().elf:
        verify(path)
