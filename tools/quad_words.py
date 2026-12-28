"""Check all computed ARM suffix targets and the matched four-selector scans."""

from argparse import ArgumentParser
from pathlib import Path
from subprocess import check_output

from armprobe.report import require

NAMES = ("Pair", "Plain", "Hide", "Jump", "Prime")
GET = 0xe18260d5
SUM = (0xe6188f16, 0xe6199f17)
END = (0xe6bf6078, 0xe1a07848, 0xe6bf8079, 0xe1a09849, 0xe8a003c0, 0xe151000b)
TAIL = (0xe5715001, 0xe1a05185, GET, *SUM)
IDS = (0xe0035184, 0xe00352a4, 0xe00356a4, 0xe0035aa4)
SUB = 0xe25cc004
LOOP = (0xe49b4004, *(w for x in IDS for w in (x, GET, *SUM)), SUB, 0xaaffffec)
SCHEDULE = (0,1,2,5,3,4,6,9,7,8,10,13,11,12,14,17,15,16,18)
HIDE = tuple(LOOP[k] for k in SCHEDULE)


def check(table):
    require(set(table)==set(NAMES), "missing or repeated scan")
    require(sorted(SCHEDULE)==list(range(19)), "invalid schedule")
    loops = []
    targets = {}
    for key in NAMES:
        pc = table[key][0][0]
        w = tuple(v for _,v in table[key])
        require([a for a,_ in table[key]]==list(range(pc,pc+4*len(w),4)), "instruction gaps")
        require(w[0:7]==(0xe52de008,0xe59d000c,0xe59db010,0xe59d2014,0xe59de018,
                            0xe59d101c,0xe081100b) and w[7]==0xe59f3000+4*(len(w)-10)
                and w[-2:]==(0xeafffffe,2040), "changed call or mask "+key)
        require(w[8:10]==(0xe571c001,0xe89e0300), "unsigned count and bias "+key)
        if key=="Pair":
            require(w[10:30]==(0xe25cc002,0xba00000a,0xe0db40b2,IDS[0],GET,IDS[1],
                                *SUM,GET,0xe25cc002,*SUM,0xaafffff4,0xe31c0001,0x0a000004,
                                *TAIL), "pair body")
            end = 30
        else:
            loops.append(pc+48)
            prime = int(key=="Prime")
            require(w[10:12]==(SUB,0xba000012+prime), "four-word count or exit "+key)
            body = LOOP if key=="Plain" else HIDE
            if prime:
                body = (*HIDE[:16],0xa49b4004,*HIDE[16:])
            end = 12+len(body)
            require(w[12:end]==body, "unmatched loop "+key)
            if key in ("Plain","Hide"):
                require(w[end:end+9]==(0xe29cc004,0x0a000006,*TAIL,0xe25cc001,0x1afffff8),
                        "tail loop "+key)
                end += 9
            else:
                require(w[end:end+8]==(0xe08cc10c,0xe04ff10c,*(0,)*6), "dispatch "+key)
                branch = end+1
                end += 8+3*5
                landing = set()
                for n in range(256):
                    rem = n-4
                    while rem>=0:
                        rem -= 4
                    # A32 PC points two instructions ahead. Relative
                    # displacements here are expressed in instructions.
                    dest = branch+2-5*rem
                    require(dest==end-5*(n%4) and w[dest:end]==TAIL*(n%4), "unsafe target")
                    landing.add(pc+4*dest)
                require(len(landing)==4, "suffix targets")
                targets[key] = sorted(landing)
        back = 0x1a000000 | ((8-(end+6)-2)&0xffffff)
        padding = (0,)*6 if key in ("Plain","Hide") else ()
        require(w[end:-2]==(*END,back,0xe49df008,*padding), "output or repeat "+key)
    require(len(set(loops))==4 and len({p%32 for p in loops})==1, "unaligned controls")
    return targets


def disassemble(elf):
    pattern = "indexpanel[.]quads("+"|".join(NAMES)+")ARM$"
    table = {}
    lines = check_output(["go","tool","objdump","-s",pattern,str(elf)],text=True)
    for line in lines.splitlines():
        parts = line.split()
        if not parts:
            continue
        if parts[0]=="TEXT":
            key = parts[1].rsplit(".quads",1)[1].split("ARM(")[0]
            require(key not in table,"duplicate symbol")
            table[key] = []
        else:
            table[key].append((int(parts[1],16),int(parts[2],16)))
    return check(table)


if __name__=="__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("elf", type=Path, nargs="+")
    for f in cli.parse_args().elf:
        for name,landings in disassemble(f).items():
            print(f,name,*(hex(pc) for pc in landings))
