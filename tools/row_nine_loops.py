"""Identify the five literal ARMv6 row loops in a linked probe image."""
from argparse import ArgumentParser
from collections import defaultdict
from pathlib import Path
import re
from subprocess import check_output

from armprobe.report import require
from row_duo_loops import digest
from row_order import output

ROOT = Path(__file__).resolve().parents[1]/"results/row-order/nine/arm"


def decode(elf):
    code = check_output(["go","tool","objdump","-s","indexpanel[.]nine(Triple|Double|Pipe|Pivot)ARM$",elf],text=True)
    result = defaultdict(list)
    name = None
    for row in code.splitlines():
        if row.startswith("TEXT "):
            name = re.search(r"nine(\w+)ARM\(",row).group(1)
            words = {}
            continue
        fields = row.split()
        if not fields:
            continue
        require(name is not None and len(fields)>=3 and re.fullmatch("[0-9a-f]{8}",fields[2]),"unexpected disassembly")
        pc,instr = (int(x,16) for x in fields[1:3])
        words[pc] = instr
        if instr>>24 not in (0x1a,0x3a,0x5a) or instr&0x800000==0:
            continue
        first = pc+8+4*((instr&0xffffff)-(1<<24))
        ops = tuple(words[j] for j in range(first,pc+4,4))
        require(all((v>>25)&7!=5 for v in ops[:-1]),"internal loop branch")
        result[name].append((first,ops))
    return result


def audit(elf):
    loops = decode(elf)
    require({k:len(v) for k,v in loops.items()}==dict(Triple=1,Double=1,Pipe=1,Pivot=2),"compiled loops")
    require(loops["Pipe"][0][0]%32==loops["Double"][0][0]%32,"mismatched loop alignment")
    for name,index,rows,n in (("Triple",0,1,44),("Double",0,1,42),("Pipe",0,1,42),
                              ("Pivot",0,4,172),("Pivot",1,1,51)):
        start,ops = loops[name][index]
        group = name if index==0 else "Tail"
        require(len(ops)==n,f"{group} loop length {len(ops)}")
        loads = [v for v in ops if v&0xff700fff==0xe10000de]
        signs = [(v>>23)&1 for v in loads]
        bases = [v>>16&15 for v in loads]
        regs = [v>>12&15 for v in loads]
        require(len(loads)==9*rows,"number of table entries")
        require(regs==([8,6,6,6,6,4,6,4,6] if name=="Pipe" else [8]+[6]*8)*rows,"destinations")
        require(sum(v in (0xe6188f14,0xe6188f16) for v in ops)==8*rows and
                sum(v in (0xe6199f15,0xe6199f17) for v in ops)==8*rows,"SADD16 count")
        require(ops.count(0xe8a003c0)==rows,"STMIA count")
        if name=="Pivot":
            require(signs==([1,0]*4+[1])*rows and bases==[2,2,3,3,4,4,5,5,5]*rows,"pivot addresses")
            require(ops[-1]>>24==0x1a,"pivot branch")
        else:
            require(all(signs),"positive offsets")
            if name=="Triple":
                require(bases==[2]*3+[3]*3+[4]*3 and ops.count(0x5491c004)==1 and ops[-1]>>24==0x5a,
                        "triple predication")
            else:
                require(bases==[2]*5+[3]*4 and ops.count(0xe1b05085)==1 and ops.count(0x38b11030)==1
                        and ops[-1]>>24==0x3a,"carry predication")
        print(group,"start mod 32",start%32,"instructions",len(ops))
        yield dict(kernel=group,rows=rows,insns=len(ops),positive=sum(signs),
                   negative=len(signs)-sum(signs),digest=digest(ops))


if __name__=="__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("elf",type=Path)
    cli.add_argument("--check",action="store_true")
    args = cli.parse_args()
    output(ROOT/"loops.csv",audit(args.elf),args.check)
