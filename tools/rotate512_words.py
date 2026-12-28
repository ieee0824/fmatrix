"""Check the independently tagged P4 rotation experiment.

Without ELF paths, inspect assembler output. With ELF paths, inspect
pairsRotateARM in each linked binary. Neither mode executes the kernel.
"""
from argparse import ArgumentParser
from pathlib import Path

from armprobe.report import require
from four512_words import (GET, IDS, LOAD, POS, PROMOTE, READ, SAVE, SOURCE, SUM,
                           assemble, check as check_reference, check_counts,
                           linked_words, scan_cost, target)

ROTATE = SOURCE.with_name("rotate512_arm.s")
ROT = 0xe0035c74
COND_ROT = 0x50035c74


def entry_registers(code, start, pc, h, word, bits, landing):
    """Interpret entry data flow, including the *actual* register used for PC.

    D4/D3, the first table offset and the packed counts are simultaneously
    live. An address calculation that clobbers D before ADD LR,PC,D must fail
    even when the rest of the expanded instructions have the correct spacing.
    """
    regs = [0x4df021cd]*16
    regs[3] = ((1<<bits)-1)<<3
    regs[4] = h
    regs[6] = h&3
    regs[12] = (255<<8)|129
    for i in range(start,pc+1):
        x = code[i]
        regs[15] = 4*(i+2)
        if x==LOAD:
            regs[8] = regs[9] = 0
            continue
        if x==READ:
            regs[4] = word
            continue
        require(x>>26==0x38, "entry must be unconditional data processing")
        a = regs[(x>>16)&15]
        if x&(1<<25):
            b = x&255
            shift = ((x>>8)&15)*2
            b = (b>>shift)|(b<<(32-shift))
        else:
            b = regs[x&15]
            shift = (regs[(x>>8)&15]&255) if x&16 else ((x>>7)&31)
            kind = (x>>5)&3
            if kind==0:
                b <<= shift
            else:
                require(kind==3 and x&16, "unmodeled register shift")
                shift &= 31
                b = (b>>shift)|(b<<(32-shift))
        op = (x>>21)&15
        require(op in (0,4,13,14), "unmodeled opcode")
        regs[(x>>12)&15] = {0:a&b,4:a+b,13:b,14:a&~b}[op]&0xffffffff
    require(regs[14]==4*landing, "live PC displacement clobbered")
    require(regs[5]==((word>>(bits*(h&3)))&((1<<bits)-1))*8, "first offset clobbered")
    low = 29+(8*h if bits==8 else 9*(h&3))
    require(regs[12]==(255<<20)|(129<<12)|low, "packed counts clobbered")


def check(code, reference):
    check_reference(reference)
    require(code[:13]==reference[:13], "frame or count mismatch")
    old_short = target(reference,13,0x2a)
    short = target(code,13,0x2a)
    require(short==old_short+5 and len(code)==len(reference)+5, "long dispatch cost")
    p = 14

    def take(*words):
        nonlocal p
        require(code[p:p+len(words)]==words,f"unexpected word at +{4*p:#x}")
        p += len(words)

    take(0xe1a0c60c,0xe08cc184,0xe28cc01d,0xe3c46003,0xe0866204,READ,LOAD,ROT)
    pc = p
    take(0xe08fe006,0xe1a0f00e)
    slots = []
    for _ in range(31):
        for k in range(4):
            slots.append(p)
            take(GET)
            if k==3:
                take(READ,SUM[0],IDS[0],SUM[1])
            else:
                take(IDS[k+1],*SUM)
    slots.append(p)
    for x in (*IDS[1:],POS):
        take(GET,x,*SUM)
    require(p-(pc+2)==543,"body width")
    take(*PROMOTE,*SAVE,0xe25cc601,0x549b4004,0x58920300,COND_ROT,0x51a0f00e)
    for h,start in enumerate(slots):
        t = 128-h
        for value in (0,0xffffffff,0x80a503f1):
            entry_registers(code,14,pc,h,value,8,start)
        require(start==pc+2+4*h+(h>>2) and code[start]==GET,"bad long landing")
        row = code[start:p]
        require(row.count(GET)==t and row.count(READ)==(t-1)//4,"read counts")
        require([x for x in row if x in IDS]==[IDS[j%4] for j in range(h+1,128)],
                "next index order")
        require(len(row)==10+4*t+(t+3)//4,"cost per row")
        require(all(row[i+1] not in SUM for i,x in enumerate(row) if x==GET),
                "direct table-load consumer")
        require(all(row[i+1] not in IDS for i,x in enumerate(row) if x==READ),
                "direct next-word consumer")
    take(0xe28ccaff,0xe1b0c62c)
    require(target(code,p,0x1a)==9,"group backedge")
    p += 1
    take(0xe2800a01,0xe151000b)
    require(target(code,p,0x1a)==8,"tile backedge")
    p += 1
    take(0xe49df008)
    require(p==short,"unexpected body end")
    # Every short-group word is shared with the baseline. Relative
    # branches to the original group/tile loop must move by five words.
    for i,x in enumerate(reference[old_short:],old_short):
        if x>>24==0x1a:
            stop = target(reference,i,0x1a)
            require(stop in (8,9) and target(code,i+5,0x1a)==stop,"short backedge")
        else:
            require(code[i+5]==x,"short suffix mismatch")
    return len(slots)


def check_rotation():
    """Test the shared rotation identity for 8-bit P4 and 9-bit P3."""
    check_counts()
    for active in range(1,130):
        for n in range(256):
            for low in (29,1021):
                packed = ((n<<8)|active)<<12 | low
                require(0<=packed<1<<31,"packed overflow")
                after = packed-(1<<20)
                if n:
                    require(after>=0 and (after&4095)==low and after>>12==((n-1)<<8)|active,
                            "lost rotation")
                else:
                    require(after<0 and (after+0xff000)>>12==active-1,"group reconstruction")
    for bits,valid in ((8,range(125)),(9,range(1,169))):
        mask = (1<<bits)-1
        for h in valid:
            r = h&3
            if bits==9 and r==3:
                continue
            stored = 29+(8*h if bits==8 else 9*r)
            shift = stored&31
            require(stored<4096 and shift==(bits*r-3)%32,"shift or spill")
            for id_ in range(mask+1):
                selected = id_<<(bits*r)
                # All other bits clear and all other bits set.
                for value in (selected,selected | (0xffffffff ^ (mask<<(bits*r)))):
                    rotated = (value>>shift)|(value<<(32-shift))
                    require(rotated&(mask<<3)==id_<<3,"wrong table address")


def diagnostics(lengths):
    """Upper count of P4 table-to-add adjacencies that can be separated."""
    groups = sum(sum(t>=4 for t in set(lengths[j:j+256])) for j in range(0,len(lengths),256))
    long_rows = sum(t>=4 for t in lengths)
    separated = sum(t-4-(t-4+3)//4 for t in lengths if t>=4)
    base = scan_cost(lengths)[1]
    return base,base+5*groups,groups,long_rows,separated


def fixtures():
    from arbored_pairs_rival import row_lengths
    from multi_origin_rival import raw_terms
    values = (0,0,0,0,0)
    for count,(_,_,m,occ,_,_) in enumerate(raw_terms(),1):
        row = diagnostics(row_lengths(occ,m)[::-1])
        values = tuple(a+b for a,b in zip(values,row))
        if count in (14,42):
            a,b,g,n,d = values
            print(count,"cases, scans",a,"to",b,"long groups",g,"long rows",n,
                  "direct dependencies separated",d)
    require(count==42,"incomplete corpus")


def verify(elf):
    addr,code = linked_words(elf,"pairsRotateARM")
    # The reference symbol need not be live in a filtered probe.
    print(elf,hex(addr),len(code)*4,"bytes",check(code,assemble()),"long entries")


if __name__=="__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("elf",type=Path,nargs="*")
    cli.add_argument("--fixtures",action="store_true")
    args = cli.parse_args()
    check_rotation()
    if not args.elf:
        code = assemble(ROTATE)
        print(ROTATE.name,len(code)*4,"bytes",check(code,assemble()),"long entries")
    for elf in args.elf:
        verify(elf)
    if args.fixtures:
        fixtures()
