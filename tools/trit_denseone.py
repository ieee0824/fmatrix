"""A32 instruction and pair-order checks for the 128-column int8 control.

The symbolic checks take either an assembled listing or a linked ELF.
The optional --fixtures check uses only the saved 26 book panels.
"""
from argparse import ArgumentParser
from collections import Counter, defaultdict
from hashlib import sha256
import os
from pathlib import Path
import re
from struct import pack, iter_unpack
from subprocess import check_output

from armprobe.report import require
from four512_words import target


ROOT = Path(__file__).resolve().parents[1]
SOURCE = ROOT/"internal/tritdenseone/kernel_arm.s"
SYMBOLS = ("buildARM","scanARM")


def code(elf=None):
    if elf:
        for name in SYMBOLS:
            text = check_output(["go","tool","objdump","-s",f"tritdenseone[.]{name}$",str(elf)],text=True)
            lines = [r.split() for r in text.splitlines() if r.strip() and not r.startswith("TEXT")]
            addresses = [int(x[1],16) for x in lines]
            require(lines and addresses == list(range(addresses[0],addresses[0]+4*len(lines),4)),
                    "missing, duplicated or discontinuous symbol "+name)
            yield name, tuple(int(x[2],16) for x in lines)
        return
    goroot = Path(check_output(["go","env","GOROOT"],text=True).strip())
    listing = check_output(["go","tool","asm","-p","fmatrix/internal/tritdenseone","-I",
                            str(goroot/"pkg/include"),"-S","-o",os.devnull,str(SOURCE)],
                           text=True,env=dict(os.environ, GOOS="linux", GOARCH="arm", GOARM="6"))
    result = {}
    for line in listing.splitlines():
        match = re.match(r"\S+[.](\w+) STEXT ",line)
        if match:
            name = match[1]
            require(name not in result, "duplicate assembly symbol")
            result[name] = bytearray()
        raw = re.match(r"^\s*0x([0-9a-f]+) ((?:[0-9a-f]{2} ){4,16})",line)
        if raw:
            require(len(result[name]) == int(raw[1],16), "listing gap")
            result[name].extend(bytes.fromhex(raw[2]))
    require(set(result)==set(SYMBOLS), "assembly symbols")
    for name in SYMBOLS:
        yield name, tuple(x for x, in iter_unpack("<I",result[name]))




def price(m,aligned=True):
    require(m>0,"missing left rows")
    q,r = divmod(m,4)
    right = 86 if aligned else 263
    scan = 6+7*bool(q)+583*q+165*r
    return dict(left=128*m,table=256,right=right,scan=scan,total=right+scan,
                terms=128*m,passes=1,peak=128,refs=0,read=0,write=4*m,
                right_read=128,table_write=256,table_read=256*(q+r))


def layout(rows):
    """Transpose each four-row group at word granularity."""
    full = len(rows)//4*4
    for i in range(0,full,4):
        for j in range(0,128,4):
            for r in rows[i:i+4]:
                yield from r[j:j+4]
    for r in rows[full:]:
        yield from r


def right_lanes(b):
    return [(b[j],b[j+2]) for i in range(0,128,4) for j in (i,i+1)]


def evaluate(data,b):
    """Use the four-byte words exactly as stored by layout()."""
    require(len(data)%128==0 and len(b)==128,"shape")
    m = len(data)//128
    pairs = right_lanes(b)
    p = 0
    out = []
    for rows in [4]*(m//4)+[1]*(m%4):
        acc = [0]*rows
        for j in range(0,64,2):
            for i in range(rows):
                for half in range(2):
                    x,y = pairs[j+half]
                    acc[i] += data[p+half]*x+data[p+2+half]*y
                p += 4
        out.extend(acc)
    require(p==128*m and max(map(abs,out))<=128**3,"bound or input")
    return out


def small():
    def signed(x):
        return (x+128)%256-128
    digest = sha256()
    for m in (1,2,3,4,5,6,7,8,509):
        rows = [tuple(signed(37*j+19*i+13*(j%5)) for j in range(i*128,i*128+128))
                for i in range(m)]
        data = tuple(layout(rows))
        digest.update(pack(f"<{len(data)}b",*data))
        b = [signed(119*i+61) for i in range(128)]
        for x,y in right_lanes(b):
            digest.update(pack("<hh",x,y))
        answer = evaluate(data,b)
        require(answer==[sum(x*y for x,y in zip(r,b)) for r in rows],"scalar check")
        digest.update(pack(f"<{m}i",*answer))
    require(digest.hexdigest()=="b24bc24a2e9af5686e5b9a2bf1f6b749f336ca0db358e8c2e4255ff0bda27b6b",
            "Go digest")
    print("Go and Python left, right and output digest",digest.hexdigest())

    for m in range(1,4097):
        dense = price(m)["total"]
        require(876+166*m>dense,"general tritone")
        require((953+83*m<dense)==(m>=14),"sign crossover")
        require(8+100*m<dense,"all short")
        require((878+132*m<dense)==(m in (54,55) or m>=57),"partial crossover")
        require((1051+10*m<dense)==(m>=7),"one exceptional row")


def compare(c):
    data = tuple(layout(c.rows))
    require(len(data)==128*c.m,"retained bytes")
    for b,expected in zip(zip(*c.b),zip(*c.expected),strict=True):
        require(evaluate(data,b)==list(expected),"development column")
    return {"denseone":price(c.m)}


def development():
    from trit_block_sparse import saved
    from trit_few import encode
    from trit_one import price as one_price
    scores = defaultdict(Counter)
    choice = Counter()
    for c in saved():
        v = compare(c)["denseone"]
        one = one_price(c.m,all(0 not in r for r in c.rows))
        few = encode(c.rows,True)[1]
        for label,subset in (("compressed",(one,few)),("mixed",(one,few,v))):
            picked = min(subset,key=lambda z:(z["total"],z["left"]))
            choice[label] += picked["total"]
            choice[label+"_bytes"] += picked["left"]
        for k in ("all",c.band):
            scores[k].update(v)
    print("per-panel selection",dict(choice))
    names = "total right scan left table_read write".split()
    print("band",*names)
    for k,v in scores.items():
        print(k,*(v[x] for x in names))


def regs(mask):
    """Ascending register order for LDMIA and STMIA."""
    for j in range(16):
        if mask>>j&1:
            require(j not in (10,13,15),"reserved register in multiple")
            yield j


def extend(machine,op):
    """SXTB16 ROR 0 or 8, producing a pair of signed source bytes."""
    require(op&0xffff0bf0==0xe68f0070,"SXTB16")
    reg,source = op>>12&15,op&15
    require(reg not in (10,13,15),"reserved SXTB16 destination")
    word = machine[source]
    require(len(word)==4,"word used by SXTB16")
    shift = op>>10&1
    machine[reg] = (word[shift],word[shift+2])


def check_build(words):
    """Track 128 signed inputs through the aligned and unaligned paths."""
    require(words[:4]==(0xe52de008,0xe28d200c,0xe8920003,0xe3110003),
            "builder frame, arguments, alignment")
    odd = target(words,4,0x1a)
    require(words[odd-1:odd+1]==(0xe49df008,0xe3a06010),"builder split")
    require(words[-3]==0xe2566001 and target(words,len(words)-2,0x1a)==odd+1 and
            words[-1]==0xe49df008,"builder byte loop")
    expected = right_lanes(range(128))
    for aligned in (True,False):
        begin = 5 if aligned else odd+1
        body = words[begin:odd-1] if aligned else words[begin:-3]
        reps = 1 if aligned else 16
        cost = begin+len(body)+1 if aligned else 5+1+reps*(len(body)+2)+1
        require(cost==price(1,aligned)["right"],"builder positions")
        ptr = 0
        output = []
        for _ in range(reps):
            machine = {}
            for op in body:
                if aligned and op>>16==0xe8b1:          # LDMIA R1!
                    for r in regs(op):
                        require(2<=r<=5 and ptr%4==0,"word register")
                        machine[r] = tuple(range(ptr,ptr+4))
                        ptr += 4
                elif aligned and op&0xffff0bf0==0xe68f0070:
                    extend(machine,op)
                elif not aligned and op&0xffff0fff==0xe0d100d1:
                    r = op>>12&15                         # LDRSB post-increment
                    require(2<=r<=5,"byte register")
                    machine[r] = (ptr,)
                    ptr += 1
                elif not aligned and op&0xfff00ff0==0xe6800810:
                    n,d,m = op>>16&15,op>>12&15,op&15     # PKHBT LSL #16
                    require(2<=d<=5 and len(machine[n])==len(machine[m])==1,"PKHBT")
                    machine[d] = machine[n]+machine[m]
                elif op>>16==0xe8a0:                     # STMIA R0!
                    for r in regs(op):
                        output.append(machine[r])
                else:
                    raise ValueError(f"unknown right word {op:#x}")
        require(ptr==128 and output==expected,"paired right address")
    return "86 aligned / 263 unaligned"


def check_dot(body,rows):
    """Treat every multiply as a (left row, left col, right col) monomial."""
    left = tuple(layout([[(i,j) for j in range(128)] for i in range(rows)]))
    right = right_lanes(range(128))
    machine = {}
    low = high = 0
    accum = {2,3,4,5} if rows==4 else {11,12}
    for op in body:
        if op>>16==0xe8b0:
            for r in regs(op):
                require(r not in (0,1,2,3) and r not in accum,"left pointer or sum")
                machine[r] = left[low:low+4]
                low += 4
        elif op>>16==0xe8b1:
            for r in regs(op):
                require(r not in (0,1,2,3) and r not in accum,"right pointer or sum")
                machine[r] = right[high]
                high += 1
        elif op&0xffff0bf0==0xe68f0070:
            require((op>>12&15) not in (0,1,2,3),"SXTB16 pointer or sum")
            extend(machine,op)
        elif op&0xfff000f0==0xe7000010:                # SMUAD/SMLAD, no exchange
            d,a,n,m = op>>16&15,op>>12&15,op>>8&15,op&15
            require(d in accum and a in (d,15),"sum register")
            lhs,rhs = machine[m],machine[n]
            require(len(lhs)==len(rhs)==2,"dual lanes")
            terms = [(i,j,k) for (i,j),k in zip(lhs,rhs,strict=True)]
            machine[d] = terms if a==15 else machine[a]+terms
        else:
            raise ValueError(f"unknown dot word {op:#x}")
    require(low==128*rows and high==64,"input pointer endpoints")
    results = [machine[i] for i in range(2,6)] if rows==4 else [machine[11]+machine[12]]
    for i,ts in enumerate(results):
        require(sorted(ts)==[(i,j,j) for j in range(128)],"product multiplicity")


def check_scan(words):
    require(words[:4]==(0xe52de00c,0xe28d6010,0xe896000f,0xe3d34003),
            "scan frame, arguments and floor-to-four")
    tail = target(words,4,0x0a)
    require(words[5:8]==(0xe0807384,0xe58d7004,0xe58d2008),"end and output cursor")
    back = tail-5
    require(target(words,back,0x3a)==8,"four-row loop")
    require(words[back-6:back]==(0xe59d7004,0xe59d6008,0xe2411c01,
                                0xe1500007,0xe8a6003c,0xe58d6008),
            "table rewind, output and block comparison")
    require(words[back+1:tail-1]==(0xe1a02006,0xe59d301c,0xe2133003) and
            target(words,tail-1,0x0a)==len(words)-1,"residual count")
    require(words[-6:-2]==(0xe2411c01,0xe2533001,0xe08bb00c,0xe482b004) and
            target(words,len(words)-2,0x1a)==tail and words[-1]==0xe49df00c,
            "residual rewind, decrement, sum, store, return")
    check_dot(words[8:back-6],4)
    check_dot(words[tail:-6],1)
    for m in range(1,20):
        q,r = divmod(m,4)
        count = 5 + bool(q)*(3+tail-back-1) + q*(back-8+1) + r*(len(words)-tail-1)+1
        require(count==price(m)["scan"],"scan positions")
    return "6 + 7[q>0] + 583q + 165r"


def main():
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("executable",nargs="?",type=Path)
    cli.add_argument("--elf",type=Path)
    cli.add_argument("--fixtures",action="store_true")
    args = cli.parse_args()
    for name,words in code(args.elf or args.executable):
        desc = check_build(words) if name=="buildARM" else check_scan(words)
        print(name,len(words)*4,"bytes",desc,"positions")
    small()
    if args.fixtures:
        development()


if __name__=="__main__":
    main()
