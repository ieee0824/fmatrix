"""Check matched ARM loop instruction multisets and ordered memory instructions."""
from argparse import ArgumentParser
from collections import Counter
from hashlib import sha256
from pathlib import Path
from re import fullmatch
from subprocess import check_output

from armprobe.report import require
from row_order import output

ROOT = Path(__file__).resolve().parents[1]/"results/row-order/duo/arm"


def decode(elf):
    text = check_output(["go","tool","objdump","-s","indexpanel[.]duo(Two|Four)ARM$",elf],text=True)
    loops = {2:[],4:[]}
    section = None
    for line in text.splitlines():
        if line.startswith("TEXT "):
            section = 2 if ".duoTwoARM(" in line else 4
            words = {}
            continue
        fields = line.split()
        if not fields:
            continue
        require(section is not None and len(fields)>=3 and fullmatch("[0-9a-f]{8}",fields[2]),
                "unrecognized disassembly")
        pc,opcode = (int(x,16) for x in fields[1:3])
        words[pc] = opcode
        if opcode >> 24 != 0x1a or not opcode & 0x800000:
            continue  # not a backwards A32 BNE
        start = pc+8+4*((opcode & 0xffffff)-(1<<24))
        seq = [words[k] for k in range(start,pc+4,4)]
        # Ignore the odd tail jumping back into the byte loop.
        if any(x>>25 & 7 == 5 or x == 0xe49df008 for x in seq[:-1]):
            continue
        loops[section].append(seq)
    return loops


def memory(seq):
    for v in seq:
        # Single-register LDR(B), STMIA, or LDRD with register offset.
        single = (v >> 26) & 3 == 1 and v & 0x02000010 != 0x02000010
        if single or (v >> 25) & 7 == 4 or v & 0xfff00ff0 == 0xe18000d0:
            yield v


def digest(seq):
    return sha256(b"".join(w.to_bytes(4,"little") for w in seq)).hexdigest()


def audit(loops):
    for n,steps in loops.items():
        require(len(steps)==4,"expected four loops per table count")
        for pos,labels in enumerate((("serial","issue"),("word","early"))):
            a,b = steps[2*pos:2*pos+2]
            rows = 2 if n==2 and pos else 1
            m = list(memory(a))
            expected = (15,25) if not pos else (25,23)
            require(len(a)==expected[n//2-1] and a!=b and Counter(a)==Counter(b),"different instructions")
            require(m==list(memory(b)),"memory order")
            require(len(m)==((1 if pos else n) + n*rows + rows + int(pos and n==4)),
                    "unexpected memory op count")
            require(sum(v & 0xfff00ff0 == 0xe18000d0 for v in m)==n*rows,"LDRD count")
            require(a.count(0xe6188f16)==a.count(0xe6199f17)==rows*(n-1),"SADD16 count")
            require(a.count(0xe8a003c0)==rows,"STMIA count")
            for label,seq in zip(labels,(a,b),strict=True):
                yield dict(method=f"{label}{n}",rows=rows,instructions=len(seq),memory_ops=len(m),
                           ordered=digest(seq),multiset=digest(sorted(seq)),memory=digest(m))


def main():
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("guest",type=Path,help="Go bench.elf or board.elf")
    cli.add_argument("--check",action="store_true")
    args = cli.parse_args()
    result = list(audit(decode(args.guest)))
    output(ROOT/"loops.csv",result,args.check)
    print("verified 4 loop pairs with identical ARM instructions and memory order")


if __name__=="__main__":
    main()
