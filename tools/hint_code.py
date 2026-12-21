"""Confirm instruction matching in the eight ARM1176 PLD experiments.

Use llvm-nm only to identify the ranges. Compare actual ARM instruction
words of the pinned image, adjusting only PC-relative literal distances.
"""
import argparse
from hashlib import sha256
from pathlib import Path
from struct import unpack_from
import subprocess

from stack27 import RELEASES

ENTRY=0x01000000
NOP=0xe320f000
OUT=0xf7d0f105
IDS={8:0xf7d2f004,16:0xf7d2f084}


def inspect(code,symbols,width):
    reference=None
    table=None
    for mask,tag in enumerate(("nop","out","ids","both")):
        name=f"ref{width}_{tag}"
        addr,size=symbols[name]
        if (addr%32 or size%4 or not ENTRY<=addr<addr+size<=ENTRY+len(code)):
            raise ValueError("unmatched kernel alignment or range")
        words=list(unpack_from(f"<{size//4}I",code,addr-ENTRY))
        pos=11 if width==8 else 10
        # CMP r3,#1 and a branch skipping both slots for the last row.
        if words[pos-2:pos]!=[0xe3530001,0x0a000001]:
            raise ValueError("missing next-row guard")
        slots=[OUT if mask&1 else NOP, IDS[width] if mask&2 else NOP]
        if words[pos:pos+2]!=slots:
            raise ValueError(f"wrong prefetch addresses in {name}")
        words[pos:pos+2]=[NOP,NOP]
        if width==8:
            if words[4]>>12 != 0xe59fb or words[4]&3:
                raise ValueError("scale lookup is not a word-aligned PC-relative load")
            location=addr+4*4+8+(words[4]&4095)
            if table is None:
                table=location
            if location!=table or not ENTRY<=location<=ENTRY+len(code)-4:
                raise ValueError("different scale lookup address")
            words[4]=unpack_from("<I",code,location-ENTRY)[0]
        if reference is None:
            reference=words
        if words!=reference:
            raise ValueError("unexpected instruction difference")
        yield f"{name} address={addr:08x} size={size} slots={slots[0]:08x},{slots[1]:08x}"


def report(path,elf,version):
    code=path.read_bytes()
    if sha256(code).hexdigest()!=RELEASES[version]:
        raise ValueError("use the pinned application image")
    text=subprocess.check_output(["llvm-nm","-S",elf],text=True)
    symbols={n:(int(a,16),int(s,16)) for a,s,t,n in
             (v.split() for v in text.splitlines() if len(v.split())==4) if t=="T"}
    for width in (8,16):
        for row in inspect(code,symbols,width):
            print(row)
    print("PASS same row guard, instruction lengths, matched non-hint words and scale table")


if __name__=="__main__":
    p=argparse.ArgumentParser(description=__doc__)
    p.add_argument("--image",type=Path,default=Path("build/app.bin"))
    p.add_argument("--elf",type=Path,default=Path("build/app.elf"))
    p.add_argument("--version",type=int,default=30)
    args=p.parse_args()
    report(args.image,args.elf,args.version)
