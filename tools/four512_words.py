"""Verify the A32 P4 cursor, all 129 entries and every indirect branch.

No arguments assembles only four512_arm.s into a listing. ELF arguments
verify the corresponding linked symbol instead. Neither executes ARM code.
"""
import argparse
import os
from pathlib import Path
from struct import unpack
from subprocess import check_output

from armprobe.report import require
from quad_words import GET, IDS, SUM


ROOT = Path(__file__).resolve().parents[1]
SOURCE = ROOT / "internal/indexpanel/four512_arm.s"
LOAD = 0xe8920300
READ = 0xe49b4004
POS = 0xe5715001
PROMOTE = (0xe6bf6078,0xe1a07848,0xe6bf8079,0xe1a09849)
SAVE = (0xe0805205,0xe88503c0)
COUNT = 0xe25ccc01
RET = 0xe49df008
SHIFT = 0xe1a05185


def target(code,i,op):
    require(code[i]>>24==op, f"branch condition at +{4*i:#x}")
    x = code[i]&0xffffff
    return i+2+(x if x<0x800000 else x-0x1000000)


def check(code):
    """Check all words, including the skip slot mandated by the A32 PC."""
    p = 0

    def take(*words):
        nonlocal p
        require(code[p:p+len(words)]==words, f"unexpected code at +{4*p:#x}")
        p += len(words)

    def branch(op):
        nonlocal p
        at = target(code,p,op)
        require(0<=at<len(code),"branch out of range")
        p += 1
        return at

    def end():
        take(0xe29cc0ff)  # ADD.S $255,R12
        require(branch(0x1a)==group,"wrong group backedge")
        take(0xe2800a01,0xe151000b)  # 4096 output bytes and low/high cursor equality
        require(branch(0x1a)==tile,"wrong tile backedge")
        take(RET)

    take(0xe52de008,0xe59d000c,0xe59db010,0xe59d2014,0xe59d1018,
         0xe081100b,0xe3a030ff,0xe1a03183)
    tile = p
    take(0xe571c001)
    group = p
    take(0xe5714001,POS,0xe18cc405,0xe354007d)
    short = branch(0x2a)
    take(0xe3c45003,0xe0855204,LOAD,READ)
    pc = p
    take(0xe08fe005,0xe1a0f00e)
    head = p
    require(head-group+2==13 and group-tile+3==4 and tile+1==9, "control costs")

    slots = []
    for _ in range(31):
        for k,extract in enumerate(IDS):
            slots.append(p)
            take(extract,GET)
            if k==3:
                take(READ)
            take(*SUM)
    # t=4 is the last possible entry in the expanded body. The next
    # offset and final output position can be fetched ahead of both adds.
    slots.append(p)
    take(IDS[0],GET)
    for extract in IDS[1:]:
        take(extract,*SUM,GET)
    take(POS,*SUM)
    require(p-head==543+1,"expanded body plus position")
    take(*PROMOTE,*SAVE,COUNT,0x58920300,0x549b4004,0x51a0f00e)
    for h,expected in enumerate(slots):
        jump = 16*h+(h&~3)
        landing = pc+2+jump//4
        require(jump%4==0 and landing==expected,"unaligned or wrong entry")
        t = 128-h
        row = code[landing:p]
        require(row.count(GET)==t and row.count(READ)==(t-1)//4, "table or word reads")
        require([k for k in row if k in IDS]==[IDS[j%4] for j in range(h,128)], "lane order")
        require(len(row)==10+4*t+(t+3)//4, "regular row cost")
    end()
    require(p==short and len(slots)==125, "short dispatch")

    take(0xe3540080)
    zero = branch(0x2a)
    take(0xe244407d)
    pc = p
    take(0xe08ff104,0)
    table = p
    special = [branch(0xea) for _ in range(3)]
    for t in (3,2,1):
        h = 128-t
        at = pc+2+(h-125)
        require(table<=at<table+3 and special[at-table]==p,"wrong short entry")
        first = p
        take(LOAD)
        if t==3:
            take(READ,IDS[1],GET,IDS[2],*SUM,GET,IDS[3],*SUM,GET,0xe20450ff,*SUM)
        else:
            take(POS,SHIFT,GET,POS,*SUM)
            if t==2:
                take(SHIFT,GET,POS,*SUM)
        take(*PROMOTE,*SAVE,COUNT)
        require(branch(0x5a)==first,"short row backedge")
        require(p-first==10+4*t+1+(t==2),"short row cost")
        end()
    require(p==zero,"zero or invalid")
    bad = branch(0x8a)
    take(LOAD,*PROMOTE)
    first = p
    take(POS,*SAVE,COUNT)
    require(branch(0x5a)==first and p-first==5,"zero row backedge")
    end()
    require(p==bad,"invalid header exit")
    take(RET)
    require(p==len(code),"unexpected suffix or literal pool")

    # The unsigned comparisons and their condition codes were verified
    # above. Only h=0..124 and h=125..127 use computed PCs.
    dispatch = []
    for h in range(256):
        if h<125:
            dispatch.append(head+(16*h+(h&~3))//4)
        elif h<128:
            dispatch.append(target(code,pc+2+h-125,0xea))
        else:
            dispatch.append(zero if h==128 else bad)
    require(dispatch[:129]==slots+special+[zero] and len(set(dispatch[:129]))==129,
            "entry coverage")
    require(dispatch[129:]==[bad]*127 and code[bad]==RET,"reserved codes")
    return len(slots)+len(special)+1


def check_counts():
    """Each reachable downcounter step and each possible group count."""
    for remaining in range(1,130):
        for n in range(256):
            next_value = (remaining | (n<<8))-256
            if n:
                require(next_value>=0 and next_value==(remaining|((n-1)<<8)), "row counter")
            else:
                require(next_value<0 and next_value+255==remaining-1, "group counter")


def assemble(source=SOURCE):
    goroot = Path(check_output(["go","env","GOROOT"],text=True).strip())
    env = dict(os.environ,GOOS="linux",GOARCH="arm",GOARM="6")
    output = check_output(["go","tool","asm","-p","fmatrix/internal/indexpanel",
                           "-I",str(goroot/"pkg/include"),"-S","-o",os.devnull,str(source)],
                          text=True,env=env)
    data = bytearray()
    for line in output.splitlines():
        parts = line.split()
        if len(parts)<2 or not parts[0].startswith("0x") or len(parts[1])!=2:
            continue
        require(int(parts[0],16)==len(data),"listing offsets")
        for field in parts[1:17]:
            if len(field)!=2 or not all(x in "0123456789abcdef" for x in field):
                break
            data.append(int(field,16))
    require(len(data)>0 and len(data)%4==0,"empty or incomplete listing")
    return unpack(f"<{len(data)//4}I",data)


def linked_words(elf,symbol):
    lines = check_output(["go","tool","objdump","-s","indexpanel[.]"+symbol+"$",str(elf)],text=True)
    require(sum(line.startswith("TEXT ") for line in lines.splitlines())==1,"missing or duplicate symbol")
    rows = [s.split() for s in lines.splitlines() if s.strip() and not s.startswith("TEXT")]
    addresses = [int(r[1],16) for r in rows]
    require(addresses and addresses==list(range(addresses[0],addresses[0]+4*len(rows),4)),
            "instruction gaps")
    return addresses[0],tuple(int(r[2],16) for r in rows)


def verify(elf):
    address,words = linked_words(elf,"pairsFourARM")
    print(elf,hex(address),4*len(words),"bytes",check(words),"widths")


def scan_cost(lengths):
    """ARM body only. The packed table and caller setup are separate."""
    m = len(lengths)
    groups = zero = small = 0
    for start in range(0,m,256):
        seen = set(lengths[start:start+256])
        groups += len(seen)
        zero += 0 in seen
        small += len(seen&{1,2,3})
    tiles = (m+255)//256
    terms = sum(lengths)
    body = 10*m-5*lengths.count(0)+4*terms+sum((v+3)//4 for v in lengths)+lengths.count(2)
    before = body+14*groups+3*zero+5*tiles
    after = body+13*groups+2*zero-small+4*tiles+9
    require(before-after==groups+zero+small+tiles-9,"P4 delta")
    return before,after


def fixtures():
    from arbored_pairs_rival import row_lengths
    from multi_origin_rival import raw_terms
    before = after = rows = thirds = 0
    for count,(_,_,m,occ,_,_) in enumerate(raw_terms(),1):
        lengths = row_lengths(occ,m)[::-1]
        old,new = scan_cost(lengths)
        before += old
        after += new
        rows += m
        thirds += lengths.count(3)
        if count in (14,42):
            print(count,"cases",rows,"rows, predicted scans",before,"to",after,
                  "saved",before-after,"three-ID positions",thirds)
    require(count==42,"incomplete corpus")


if __name__=="__main__":
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("elf",type=Path,nargs="*")
    cli.add_argument("--fixtures",action="store_true")
    args = cli.parse_args()
    check_counts()
    if not args.elf:
        w = assemble()
        print(SOURCE.name,4*len(w),"bytes",check(w),"widths")
    for path in args.elf:
        verify(path)
    if args.fixtures:
        fixtures()
