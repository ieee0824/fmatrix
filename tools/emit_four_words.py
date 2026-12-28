"""Check the one-stage 8-bit selector scanner, with no runtime or board access."""
from argparse import ArgumentParser
from collections import Counter, defaultdict
from pathlib import Path

SOURCE_A = Path(__file__).resolve().parents[1]/"internal/indexpanel/emit_four_arm.s"
IDS = (0xe00b5184,0xe00b52a4,0xe00b56a4,0xe00b5aa4)
READ = 0xe4914004
POS = 0xe17350b2
EXIT = (0xe59d4010,0xe59d5018,0xe0411004,0xe0855004,0xe0455003,0xe58d1020,0xe58d5024,0xe49df008)


def require(ok,reason):
    if not ok:
        raise ValueError(reason)


def scan_cost(hist):
    """A32 positions in one valid emitFourARM call, excluding the caller and table."""
    total = 14
    groups = 0
    for t,n in hist.items():
        if not 0<=t<=128 or n<0:
            raise ValueError("invalid width or count")
        g = (n+255)//256
        groups += g
        header = 15 if not t else 12 if t<=3 else 13
        row = (5,14,19,23)[t] if t<=3 else 10+4*t+(t+3)//4
        total += g*header + n*row
    if not 1<=groups<=255:
        raise ValueError("a stage must have 1..255 groups")
    return total


def check(code):
    """Validate every word. Recompute each row price from its actual entry."""
    from four512_words import COUNT, GET, LOAD, PROMOTE, RET, SAVE, SUM, target
    code = tuple(code)
    p = 0

    def take(*expected):
        nonlocal p
        require(code[p:p+len(expected)]==expected,f"unexpected instruction at +{p*4:#x}")
        p += len(expected)

    def jump(op):
        nonlocal p
        d = target(code,p,op)
        require(0<=d<len(code),"branch target")
        p += 1
        return d

    def done():
        take(0xe29cc0ff)
        require(jump(0x1a)==group,"group backedge")
        take(*EXIT)

    def prices(t,header,row):
        for n in (1,2,255,256,257,512,513,16384):
            expected = group + len(EXIT) + ((n+255)//256)*(header+2)+n*row
            require(expected==scan_cost({t:n}),f"width {t} count {n}")

    # 8-byte frame. LDMIA R5 reads dst,src,table,size,groups into R0..3,R12.
    take(0xe52de008,0xe28d500c,0xe895100f,0xe0833001,0xe3a0b0ff,0xe1a0b18b)
    group = p
    take(0xe5734001,0xe5735001,0xe18cc405,0xe354007d)
    short = jump(0x2a)
    prefix = p-group
    take(0xe3c45003,0xe0855204,LOAD,READ)
    pc = p
    take(0xe08fe005,0xe1a0f00e)
    head = p
    slots = []
    for _ in range(31):
        for k,extract in enumerate(IDS):
            slots.append(p)
            take(extract,GET)
            if k==3:
                take(READ)
            take(*SUM)
    slots.append(p)
    take(IDS[0],GET)
    for extract in IDS[1:]:
        take(extract,*SUM,GET)
    take(POS,*SUM,*PROMOTE,*SAVE,COUNT,0x58920300,0x54914004,0x51a0f00e)
    for h,entry in enumerate(slots):
        require(pc+2+(16*h+(h&~3))//4==entry,"long entry")
        t = 128-h
        body = code[entry:p]
        require(body.count(GET)==t and body.count(POS)==1 and body.count(READ)==(t-1)//4,
                "selector, position or word count")
        require([v for v in body if v in IDS]==[IDS[i%4] for i in range(h,128)],"lane order")
        # The first READ is executed on entry, or under PL on the previous row.
        # The last row does not load the first word of the next stage.
        prices(t,head-group,len(body))
    done()
    require(p==short and len(slots)==125,"long loop size")
    take(0xe3540080)
    zero = jump(0x2a)
    take(0xe244407d)
    pc = p
    take(0xe08ff104,0)
    sp = [jump(0xea) for _ in range(3)]
    for t in (3,2,1):
        require(target(code,pc+2+(128-t-125),0xea)==p,"short entry")
        row = p
        take(LOAD,READ)
        if t==1:
            take(IDS[0],GET,0xe0805624,*SUM,*PROMOTE,SAVE[1])
        elif t==2:
            take(IDS[0],GET,IDS[1],*SUM,GET,0xe1a05824,*SUM,*PROMOTE,*SAVE)
        else:
            take(IDS[1],GET,IDS[2],*SUM,GET,IDS[3],*SUM,GET,POS,*SUM,*PROMOTE,*SAVE)
        take(COUNT)
        require(jump(0x5a)==row,"short row loop")
        prices(t,prefix+pc+2-short,p-row)  # PC-add and one branch, never the skipped word.
        done()
    require(p==zero,"zero entry")
    invalid = jump(0x8a)
    take(LOAD,*PROMOTE)
    row = p
    take(POS,*SAVE,COUNT)
    require(jump(0x5a)==row,"zero row loop")
    prices(0,prefix+2+row-zero,p-row)
    done()
    require(p==invalid,"invalid entry")
    take(0xe3a04000,0xe58d4020,0xe58d4024,RET)
    require(len(code)==p and len(set(slots+sp+[zero]))==129,"unknown code or repeated entry")
    return 129


def fields():
    # Positive ID pairs and all possible positions are independent bit fields.
    for i in range(16384):
        one = (i<<16)|255
        two = (i<<16)|0xfffe
        require(one>>12==16*i and (two>>16)<<4==16*i,"absolute address")
    for a in range(1,256):
        for b in range(1,256):
            v = (16383<<16)|(b<<8)|a
            require((v<<3)&2040==8*a and (v>>5)&2040==8*b,"short ID overlap")
    for groups in range(1,256):
        for remaining in range(256):
            q = (remaining<<8|groups)-256
            if remaining:
                require(q>=0 and q==(((remaining-1)<<8)|groups),"row countdown")
            else:
                require(q<0 and q+255==groups-1,"stage countdown")
    for t in range(129):
        j = (t+3)//4 if t>=2 else 0
        saved = 2*t+2 - (4*((t+3)//4)+2*(t not in (1,2)))
        require(j<=saved<=4*j,"byte / extra-row-instruction bounds")


def fixtures():
    """Price the four schedules independently of the physical input layout."""
    from emit_fixed import cases
    from emit_half_words import scan_cost as half_cost
    from emit_packet import packets
    totals = defaultdict(Counter)
    for c in cases():
        for name,(plan,_) in packets(c).items():
            for s in plan.stages:
                hist = Counter(len(ids) for _,ids in s.rows)
                half = half_cost(hist)
                delta = 3
                saved = 0
                rows = 0
                for t,n in hist.items():
                    g = (n+255)//256
                    delta += g*(3 if not t else 1 if t<=3 else 2)
                    if t>=2:
                        rows += n*((t+3)//4)
                    saved += n*(2*t+2-4*((t+3)//4)-2*(t not in (1,2)))
                four = scan_cost(hist)
                require(four-half==delta+rows and rows<=saved<=4*rows,"stage tradeoff")
                align = 2*(s.stop<plan.n and sum(t*n for t,n in hist.items())%2)
                for band in ("all",c.band):
                    totals[band,name].update(stages=1,A=four,C=half,J=rows,
                                             saved=saved,padding=align)
    for (band,name),v in sorted(totals.items()):
        print(band,name,*v.values())


def main():
    from four512_words import assemble, linked_words
    ap = ArgumentParser(description=__doc__)
    ap.add_argument("elf",type=Path,nargs="*")
    ap.add_argument("--fixtures",action="store_true")
    args = ap.parse_args()
    fields()
    if not args.elf:
        code = assemble(SOURCE_A)
        print(SOURCE_A.name,4*len(code),"bytes",check(code),"widths")
    for path in args.elf:
        address,code = linked_words(path,"emitFourARM")
        print(path,hex(address),4*len(code),"bytes",check(code),"widths")
    if args.fixtures:
        fixtures()


if __name__=="__main__":
    main()
