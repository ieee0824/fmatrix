"""Check both A32 dictionary updaters, including each 1..4096 entry and tail."""
from argparse import ArgumentParser
import os
from pathlib import Path
import re
from struct import iter_unpack
from subprocess import check_output


SOURCE = Path(__file__).resolve().parents[1]/"internal/indexpanel/trit_build_arm.s"
FUNCTIONS = {"tritBuildARM":False, "tritBuildDualARM":True}
RET = 0xe28ef000
FETCH = (0xe4913004, 0xe00c4183, 0xe00c5323, 0xe18060d4, 0xe18080d5)
SINGLE = (0xe1b04a23, 0x36166f18, 0x36177f19, 0x26166f78, 0x26177f79, 0xe18060f4)
DUAL = (0xe0804a23, 0xe6166f18, 0xe6177f19, 0xe61b8f76, 0xe61b9f77, 0xe88403c0)


def require(ok, message):
    if not ok:
        raise ValueError(message)


def update_cost(count, dual=False):
    """Zero means that Go skipped the A32 call. The initial B expansion is separate."""
    require(isinstance(count,int) and 0<=count<=4096, "command count")
    return 10+int(dual)+11*count+2*((count+7)//8) if count else 0


def assemble():
    env = dict(os.environ,GOOS="linux",GOARCH="arm",GOARM="6")
    root = check_output(["go","env","GOROOT"],text=True).strip()
    out = check_output(["go","tool","asm","-p","fmatrix/internal/indexpanel",
                        "-I",root+"/pkg/include","-S","-o",os.devnull,str(SOURCE)],
                       text=True,env=env)
    code = {}
    name = None
    for line in out.splitlines():
        header = re.match(r"\S+[.](\w+) STEXT ",line)
        if header:
            name = header[1]
            require(name in FUNCTIONS and name not in code,"missing or duplicate symbol")
            code[name] = bytearray()
        raw = re.match(r"^\s*0x([0-9a-f]+) ((?:[0-9a-f]{2} ){4,16})",line)
        if raw:
            require(name and int(raw[1],16)==len(code[name]),"instruction gap")
            code[name].extend(bytes.fromhex(raw[2]))
    require(set(code)==set(FUNCTIONS),"function coverage")
    return {k:(0,tuple(v for v, in iter_unpack("<I",b))) for k,b in code.items()}


def check(words, dual):
    """Check exact register assignments, conditional opcodes and every jump."""
    i = 0

    def take(*expected):
        nonlocal i
        require(words[i:i+len(expected)]==expected,f"unexpected word at +{4*i:#x}")
        i += len(expected)

    take(0xe28d3004,0xe8930007,0xe3a0ceff,0xe38cc008)
    if dual:
        take(0xe3a0b000)
    take(0xe2624000,0xe2044007,0xe0845084,0xe0855184)
    pc = i
    take(0xe08ff105,RET)
    start = i
    slot = FETCH+(DUAL if dual else SINGLE)
    for _ in range(8):
        take(*slot)
    end = i
    take(0xe2522008)
    require(i<len(words) and words[i]>>24==0xca,"signed BGT")
    distance = ((words[i]&0xffffff)^0x800000)-0x800000
    require(i+2+distance==start,"full-block jump")
    i += 1
    take(RET)
    require(i==len(words),"literal pool or extra instructions")
    entries = []
    for r in range(8):
        tripled = r+(r<<1)
        offset = tripled+(r<<3)
        landing = pc+2+offset
        require(landing==start+11*r and words[landing:end]==slot*(8-r),"partial block")
        entries.append(landing)
    return entries,end


def check_counts(entries,end,dual):
    """Account for the PC padding and the final non-taken BGT separately."""
    from trit_joint_pipe import update_cost as model

    require(model(0,dual)==update_cost(0,dual)==0,"empty call")
    total = set()
    for n in range(1,4097):
        left = n
        first = entries[((-n)&0xffffffff)&7]
        executed = entries[0]-1  # setup through ADD PC, never its padding word
        reads = 0
        while True:
            slots = (end-first)//11
            reads += slots
            executed += end-first+2
            left -= 8
            if left<=0:
                break
            first = entries[0]
        executed += 1
        require(-7<=left<=0 and reads==n,"program overread or missing update")
        require(executed==update_cost(n,dual)==model(n,dual),"A32 price mismatch")
        total.add(entries[(-n)&7])
    require(len(total)==8,"not all eight entry points reachable")


def pair(a,b):
    return (a&65535) | ((b&65535)<<16)


def arithmetic(op, a, b):
    """A32 GE can change, but the predicate uses only the MOVS carry."""
    sign = -1 if (op&0x60)==0x60 else 1
    return pair((a&65535)+sign*(b&65535),(a>>16)+sign*(b>>16))


def check_slot(dual):
    """Independently exercise all physical indices and overlapping writes."""
    cells = 256 if dual else 512
    stride = int(dual)+1
    seen = [set() for _ in range(3)]
    # These inputs trigger carries out of the low half, opposite signs
    # between lanes and +/-128 after sign extension.
    a = (-128,127,-1,1)
    b = (127,-128,3,-129)
    for x in range(cells):
        for y,z in ((x,x),(0,x),(cells-1,x),(cells-1-x,0),(0,cells-1),(x//2,x//2)):
            for minus in (0,1):
                px,py,pz = stride*x,stride*y+minus*dual,stride*z
                word = px|(py<<9)|((0 if dual else minus)<<19)|(pz<<23)
                offsets = ((word<<3)&4088,(word>>6)&4088,word>>20)
                require(offsets==(8*px,8*py,8*pz),"offset overlap or alignment")
                for hist,offset in zip(seen,offsets):
                    hist.add(offset//8)
                table = {}
                for j,v in ((y,b),(x,a)):
                    for s in range(stride):
                        q = tuple((1-2*s)*u for u in v)
                        table[8*(stride*j+s)] = (pair(q[0],q[2]),pair(q[1],q[3]))
                old = dict(table)
                regs = {11:0}
                regs[6],regs[7] = table[offsets[0]]
                regs[8],regs[9] = table[offsets[1]]
                carry = (word>>19)&1
                for op in (DUAL if dual else SINGLE)[1:-1]:
                    cond = op>>28
                    if cond==2 and not carry or cond==3 and carry:
                        continue
                    rd,rn,rm = (op>>12)&15,(op>>16)&15,op&15
                    regs[rd] = arithmetic(op,regs[rn],regs[rm])
                for s in range(stride):
                    table[offsets[2]+8*s] = (regs[6+2*s],regs[7+2*s])
                for s in range(stride):
                    expect = tuple((1-2*s)*(u+(1-2*minus)*v)
                                   for u,v in zip(a,a if x==y else b))
                    old[8*(pz+s)] = (pair(expect[0],expect[2]),pair(expect[1],expect[3]))
                require(table==old,"source overwritten before both loads or lane mismatch")
    require(seen[0]==seen[2]==set(range(0,512,stride)),"x/z coverage")
    require(seen[1]==set(range(512)),"y coverage")


def mutations(code,dual):
    for i in range(len(code)):
        trial = list(code)
        trial[i] ^= 1
        try:
            check(tuple(trial),dual)
        except ValueError:
            continue
        raise ValueError(f"missed mutation at +{4*i:#x}")


def main():
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("elf",type=Path,nargs="?")
    cli.add_argument("--mutations",action="store_true")
    args = cli.parse_args()
    if args.elf:
        from four512_words import linked_words
        symbols = {k:linked_words(args.elf,k) for k in FUNCTIONS}
    else:
        symbols = assemble()
    for name,dual in FUNCTIONS.items():
        address,code = symbols[name]
        entries,end = check(code,dual)
        check_counts(entries,end,dual)
        check_slot(dual)
        if args.mutations:
            mutations(code,dual)
        print(name,hex(address),4*len(code),"bytes",len(entries),"entries, counts 1..4096 OK",
              "mutations rejected "+str(len(code)) if args.mutations else "")


if __name__=="__main__":
    main()
