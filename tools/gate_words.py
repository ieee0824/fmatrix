"""Check the two-bit remainder test and aligned phase-matched ARM1176 controls."""
from argparse import ArgumentParser
from pathlib import Path

from armprobe.report import require
from four512_words import linked_words
from quad_words import END, GET, SUM, TAIL, disassemble

FLAGS = 0xe1b0cf8c
TWO = (0x3a000009,0xe5715001,0xe5714001,0xe1a05185,GET,0xe1a05184,*SUM,GET,*SUM)
CODE = {
    "Flags": (FLAGS,*TWO,0x0a000004,*TAIL),
    "Pull": (FLAGS,0x1571c001,*TWO,0x0a000003,0xe1a0518c,GET,*SUM),
}


def check(name,code,prime):
    if name=="Shadow":
        require(code==prime,"moved control differs")
        return
    # Only the PC-relative mask load changes through the end of the main loop.
    prefix = (*prime[:7],0xe59f30d8,*prime[8:32])
    tail = CODE[name]
    back = 0x1a000000|((8-(len(prefix)+len(tail)+len(END))-2)&0xffffff)
    require(code==(*prefix,*tail,*END,back,0xe49df008,0,0,0,0,0xeafffffe,2040),
            "unexpected linked word in "+name)
    require(len(code)==64 and 7+2+(code[7]&4095)//4==63,"wrong literal")
    for t in range(256):
        v = ((t&3)-4)&0xffffffff
        carry,zero = (v>>1)&1,((v<<31)&0xffffffff)==0
        odd = int(not zero)
        require(2*carry+odd==t%4,"bad carry or zero")
        order = list(range(t-t%4,t))
        if name=="Pull" and odd:
            order = order[1:]+order[:1]
        require(len(order)==len(set(order))==2*carry+odd and
                all(t-t%4<=j<t for j in order),"tail mismatch")
        overhead = 3+10*carry+5*odd if name=="Flags" else 4+10*carry+4*odd
        require(overhead==2+5*(t%4)+(1 if name=="Flags" else 2-odd),"tail issue count")


def verify(elf):
    disassemble(elf)
    _,prime = linked_words(elf,"quadsPrimeARM")
    bases = []
    for name in (*CODE,"Shadow"):
        addr,code = linked_words(elf,"gate"+name+"ARM")
        check(name,code,prime)
        bases.append(addr)
        print(name,hex(addr),len(code)*4,"bytes")
    require(len({x%32 for x in bases})==1,"different line offsets")


if __name__=="__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("elf",type=Path,nargs="+")
    for path in cli.parse_args().elf:
        verify(path)
