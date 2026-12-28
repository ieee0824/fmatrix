"""Check linked ARM bodies, including padding, before interpreting a timing contrast."""
from argparse import ArgumentParser
from pathlib import Path
from subprocess import check_output

from armprobe.report import require

CONTROL = (0xe4d15001,0xe1a05185,0xe18260d5,0xe6188f16,0xe6199f17,
           0xe4d1b001,0xe1a0b18b,0xe18260db,0xe6188f16,0xe6199f17,
           0xe2544002,0xaafffff3)
PERMUTATION = (0,5,1,2,6,3,4,7,10,8,9,11)


def check(table):
    require(len(table)==2,"missing or duplicate function")
    def extract(name):
        lines = table[name]
        pc = lines[0][0]
        require([p for p,w in lines]==list(range(pc,pc+160,4)),"linked size or gaps")
        return pc,tuple(w for p,w in lines)
    a,x = extract("biasControlARM")
    b,y = extract("biasEarlyARM")
    require(a!=b and a%32==b%32,"different loop alignment")
    require(x[:9]==y[:9] and x[21:]==y[21:] and x[-4:]==(0,)*4,"unmatched outer scan")
    require(x[9:21]==CONTROL,"control instructions")
    require(sorted(PERMUTATION)==list(range(12)) and
            y[9:21]==tuple(CONTROL[j] for j in PERMUTATION),"unexpected instruction order")
    return a+36,b+36


def disassemble(elf):
    pattern = "indexpanel[.]bias(Control|Early)ARM$"
    lines = check_output(["go","tool","objdump","-s",pattern,str(elf)],text=True)
    table = {}
    for line in lines.splitlines():
        fields = line.split()
        if not fields:
            continue
        if fields[0]=="TEXT":
            name = fields[1].rsplit(".",1)[1].split("(")[0]
            require(name not in table,"duplicate symbol")
            table[name] = []
        else:
            table[name].append((int(fields[1],16),int(fields[2],16)))
    return check(table)


if __name__=="__main__":
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("elf",type=Path,nargs="+")
    for elf in parser.parse_args().elf:
        a,b = disassemble(elf)
        print(elf,"two matched twelve-instruction loops",hex(a),hex(b),"offset",a%32)
