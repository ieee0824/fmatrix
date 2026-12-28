"""Fixed 2/3-trit tables for an A32 single core. No target execution or timing."""
from argparse import ArgumentParser
from collections import Counter
from dataclasses import dataclass
from functools import cache
from itertools import product
from struct import iter_unpack, pack, pack_into, unpack_from

from trit_pilot import cases, make, require


# Each move is +/- (one-based column). The first point is (1, 1) or (1, 0, 0).
MOVES = {
    2: (-1,-1,-2,-2,1,2,1,-2),
    3: (-2,-3,2,2,3,3,-2,-2,-1,-1,-3,-3,1,3,2,-3,-1,3,3,1,2,-1,-3,-3,1,3),
}
FIRST = {2: (1,1), 3: (1,0,0)}


def order(w):
    row = list(FIRST[w])
    seq = [tuple(row)]
    for step in MOVES[w]:
        row[abs(step)-1] += 1 if step>0 else -1
        seq.append(tuple(row))
    require(len(seq)==3**w and set(seq)==set(product((-1,0,1), repeat=w)), "Gray coverage")
    return tuple(seq)


GRAY = {w: order(w) for w in MOVES}
RANK = {w: {k:i for i,k in enumerate(GRAY[w])} for w in MOVES}


@dataclass(frozen=True)
class Layout:
    kind: str                 # pair, tri, delta
    cap: int                  # KiB
    widths: tuple             # widths of the intervals in each pass
    words: tuple              # number of full words per row in each pass
    halves: tuple             # is there an additional halfword plane?

    @property
    def planes(self):
        p = 0
        word = []
        for k in self.words:
            word.append(p)
            p += 4*k
        half = []
        for used in self.halves:
            half.append(p if used else None)
            p += 2*used
        return tuple(zip(word,half)),p

    @property
    def table(self):
        return max(sum(8*3**w for w in phase) for phase in self.widths)


def tri(n):
    return (3,)*n


LAYOUTS = {
    "pair2": Layout("pair", 2, ((2,)*24, (2,)*24, (2,)*16), (3,3,2), (0,0,0)),
    "pair4": Layout("pair", 4, ((2,)*32, (2,)*32), (4,4), (0,0)),
    "tri2": Layout("tri", 2, ((2,)+tri(8),tri(9),tri(9),tri(8),tri(8)), (1,)*5,(1,)*5),
    "tri4": Layout("tri", 4, ((2,)+tri(14),tri(14),tri(14)), (2,)*3,(1,)*3),
    "delta2": Layout("delta", 2, ((2,)+tri(9),tri(9),tri(8),tri(8),tri(8)),
                     (2,1,1,1,1), (0,1,1,1,1)),
    "delta4": Layout("delta", 4, ((2,)+tri(10),tri(16),tri(16)), (2,3,3), (0,0,0)),
}


def concatenate(seq, width):
    return sum(q<<(j*width) for j,q in enumerate(seq))


def encode(layout, rows):
    """Store full-word planes first, then halfword planes. No per-row metadata."""
    m = len(rows)
    planes,stride = layout.planes
    data = bytearray(m*stride)
    for i,row in enumerate(rows):
        require(len(row)==128, "row width")
        col = 0
        for p,widths in enumerate(layout.widths):
            ids = []
            for j,w in enumerate(widths):
                q = RANK[w][tuple(row[col:col+w])]
                col += w
                v = q
                if layout.kind=="delta" and j:
                    v += 3**widths[j-1] - previous
                previous = q
                ids.append(v)
            full,half = planes[p]
            count = layout.words[p]
            pos = m*full + 4*count*i
            if layout.kind=="pair":
                word = concatenate(ids,4)
            elif layout.kind=="tri":
                word = sum(q<<(32*(j//6)+5*(j%6)) for j,q in enumerate(ids))
            elif p==0:
                # 4-bit pair at the very top of the second word.
                word = ids[0]<<60 | concatenate(ids[1:],6)
            elif layout.cap==4:
                word = concatenate(ids,6)
            else:
                if p==1:
                    # The free field in pass zero is an absolute start for pass one.
                    seed = ids.pop(0)
                    prev = unpack_from("<I",data,8*i+4)[0]
                    pack_into("<I",data,8*i+4,prev | seed<<22)
                # W0[1:0] carries the top two bits of digit 5. The lower four
                # are H[15:12]. A single shifted OR assembles them at bit 12.
                word = ((ids[5]>>4) | (concatenate(ids[:5],6)<<2)
                        | (concatenate(ids[6:],6) | (ids[5]&15)<<12)<<32)
            require(0<=word<1<<(32*count+16*layout.halves[p]), "packed length")
            for j in range(count):
                pack_into("<I",data,pos+4*j,(word>>(32*j))&0xffffffff)
            if half is not None:
                pack_into("<H",data,m*half+2*i,word>>(32*count))
        require(col==128,"column partition")
    return bytes(data)


def signed_table(b, offset, widths):
    """Follow the fixed unit moves. Check against a dense sum independently."""
    table = []
    for w in widths:
        rows = b[offset:offset+w]
        offset += w
        v = tuple(sum(a*x for a,x in zip(FIRST[w],col)) for col in zip(*rows))
        start = len(table)
        table.append(v)
        for step in MOVES[w]:
            delta = rows[abs(step)-1]
            v = tuple(x+y if step>0 else x-y for x,y in zip(v,delta))
            table.append(v)
        for trits,item in zip(GRAY[w],table[start:],strict=True):
            require(max(map(abs,item))<=128*w and
                    item==tuple(sum(a*x for a,x in zip(trits,col)) for col in zip(*rows)),
                    "table arithmetic")
    return table


def fields(layout,p,full,tail,seed):
    """Describe the AND operand after any required bridge. Input is independent
    of the stream encoder. Each tuple is (register expression, right rotation)."""
    n = len(layout.widths[p])
    if layout.kind=="pair":
        return [(full[j//8],4*(j%8)-3) for j in range(n)]
    if layout.kind=="tri":
        seq = full+[tail]
        return [(seq[j//6],5*(j%6)-3) for j in range(n)]
    if layout.cap==2 and p:
        q = [(seed,19)] if p==1 else []
        return q+[(full[0],6*j-1) for j in range(5)]+[
            (("orr",tail,full[0]),9), (tail,-3), (tail,3)]
    q = [(full[1],25)] if not p else []
    for j in range(n-len(q)):
        k,r = divmod(6*j,32)
        expr = full[k] if r<=26 else ("pkhbt",full[k+1],full[k])
        q.append((expr,r-3))
    return q


def extract(expr, shift, mask):
    if isinstance(expr,tuple):
        op,u,v = expr
        word = ((u & 65535) | (v & 0xffff0000)) if op=="pkhbt" else (u | v<<16)
    else:
        word = expr
    word &= 0xffffffff
    if shift<0:
        val = word << -shift
    elif isinstance(expr,tuple) and expr[0]=="pkhbt":
        val = (word >> shift) | (word << (32-shift))
    else:
        val = word >> shift
    return (val & mask)>>3


def verify(c,layout,data):
    m = c.m
    planes,stride = layout.planes
    require(len(data)==m*stride<=32*m and layout.table<=layout.cap*1024, "byte budget")
    out = [[0]*4 for _ in range(m)]
    col = 0
    for p,widths in enumerate(layout.widths):
        full,half = planes[p]
        n = layout.words[p]
        table = signed_table(c.b,col,widths)
        mask = {"pair":120,"tri":248,"delta":504}[layout.kind]
        for i,row in enumerate(c.rows):
            pos = m*full+4*i*n
            require(pos%4==0,"word alignment")
            words = list(unpack_from("<"+"I"*n,data,pos))
            last = None
            if half is not None:
                addr = m*half+2*i
                require(addr%2==0,"halfword alignment")
                last = unpack_from("<H",data,addr)[0]
            seed = unpack_from("<I",data,8*i+4)[0] if layout.kind=="delta" and layout.cap==2 and p==1 else None
            parts = fields(layout,p,words,last,seed)
            cursor = start = 0
            at = col
            sums = out[i]
            for w,(val,shift) in zip(widths,parts,strict=True):
                offset = extract(val,shift,mask)
                cursor = (cursor if layout.kind=="delta" else start)+offset
                require(start<=cursor<start+3**w, "selector escaped its own block")
                require(GRAY[w][cursor-start]==row[at:at+w], "coefficient mismatch")
                x,y,z,t = table[cursor]
                sums[0]+=x
                sums[1]+=y
                sums[2]+=z
                sums[3]+=t
                start += 3**w
                at += w
            require(max(map(abs,sums))<=128*at,"packed partial sum")
        col += sum(widths)
    require(col==128 and tuple(map(tuple,out))==c.expected, "four output columns")


class Asm:
    """Generate fixed A32 instruction streams and count the executed positions."""
    def __init__(self):
        self.lines = [".syntax unified",".arm",".arch armv6",".text","kernel:"]
        self.count = Counter()
        self.words = 0
        self.kind = "fixed"
        self.repeat = 1

    def emit(self, *ops):
        self.lines.extend("    "+op for op in ops)
        self.words += len(ops)
        self.count[self.kind] += self.repeat*len(ops)

    def label(self, name):
        self.lines.append(name+":")

    def updates(self, p, w, n):
        if n>1:
            self.emit(f"mov r14, #{n}")
            self.label(f"gen{p}_{w}")
        self.repeat = n
        # B values remain unchanged in (2,3),(4,5),(11,12) for triples
        # and (2,3),(11,12) for pairs. Lanes are packed as 02 and 13.
        inputs = [2,4,11] if w==3 else [2,11]
        self.emit("ldmia r1!, {"+", ".join(f"r{x}" for x in inputs)+"}")
        for x in inputs:
            self.emit(f"sxtb16 r{x+1}, r{x}, ror #8", f"sxtb16 r{x}, r{x}")
        if w==3:
            self.emit("stmia r0!, {r2,r3}")
            prev = 2
        else:
            self.emit("sadd16 r4,r2,r11", "sadd16 r5,r3,r12")
            prev = 4
        for j,step in enumerate(MOVES[w]):
            rhs = inputs[abs(step)-1]
            op = "sadd16" if step>0 else "ssub16"
            dst = 6+2*(j%2) if w==3 else 4+2*((j+1)%3)
            self.emit(f"{op} r{dst},r{prev},r{rhs}", f"{op} r{dst+1},r{prev+1},r{rhs+1}")
            if dst==8:
                self.emit("stmia r0!, {r6-r9}" if w==3 else "stmia r0!, {r4-r9}")
            prev = dst
        if n>1:
            self.emit("subs r14,r14,#1", f"bne gen{p}_{w}")
        self.repeat = 1

    def row_address(self,reg,mult):
        self.emit(f"ldr r{reg}, [sp,#16]")
        for i in range(mult.bit_length()):
            if mult>>i&1:
                self.emit(f"add r{reg},r{reg},r14,lsl #{i}")

    def phase(self,layout,p,firstcol):
        widths = layout.widths[p]
        delta = layout.kind=="delta"
        seed = delta and p==1 and layout.cap==2
        end = p==len(layout.widths)-1
        n = layout.words[p]
        full,half = layout.planes[0][p]
        self.kind = "right"
        self.emit("ldr r0,[sp,#20]", "ldr r1,[sp,#24]")
        if firstcol:
            self.emit(f"add r1,r1,#{4*firstcol}")
        for w in (2,3):
            if w in widths:
                self.updates(p,w,widths.count(w))

        self.kind = "fixed"
        mask = {"pair":120,"tri":248,"delta":504}[layout.kind]
        self.emit("ldr r0,[sp,#12]", "ldr r14,[sp,#28]", f"mov r11,#{mask}")
        self.row_address(1,full)
        if half is not None:
            self.row_address(5,half)
        else:
            self.emit("mov r5,r14")
        if seed:
            self.emit("ldr r2,[sp,#16]", "add r2,r2,#4")
        else:
            self.emit("ldr r2,[sp,#20]")

        self.kind = "rows"
        self.label(f"row{p}")
        if p:
            self.emit("ldrd r8,r9,[r0]")
        if delta:
            self.emit("ldr r12,[sp,#20]" if seed else "mov r12,r2")
        # r3:r4 hold up to two words. Reload these after the old word's
        # last use; r5 is a row counter or the halfword stream, never both.
        if n>1:
            self.emit("ldmia r1!,{r3,r4}")
        else:
            self.emit("ldr r3,[r1],#4")
        if half is not None and n==1:
            self.emit("ldrh r4,[r5],#2")
        digits = fields(layout,p,[3,4,3,4][:n],4 if n==1 else 3,14)
        for j,(expr,shift) in enumerate(digits):
            if seed and j==0:
                self.emit("ldr r14,[r2],#8")
            if n==3 and j==10:
                self.emit("ldr r3,[r1],#4")
            if n==4 and j==16:
                self.emit("ldmia r1!,{r3,r4}")
            if half is not None and n==2 and j==12:
                self.emit("ldrh r3,[r5],#2")
            rotate = False
            if isinstance(expr,tuple):
                op,a,b = expr
                if op=="pkhbt":
                    self.emit(f"pkhbt r14,r{a},r{b}")
                    rotate = True
                else:
                    self.emit(f"orr r14,r{a},r{b},lsl #16")
                expr = 14
            move = "ror" if rotate else "lsl" if shift<0 else "lsr"
            suffix = f",{move} #{abs(shift)}" if shift else ""
            self.emit(f"and r14,r11,r{expr}{suffix}")
            if not delta and j:
                base = 2 if j==1 else 12
                self.emit(f"add r12,r{base},#{8*3**widths[j-1]}")
            ptr = 12 if delta or j else 2
            dest = 8 if not p and not j else 6
            wb = "!" if delta else ""
            self.emit(f"ldrd r{dest},r{dest+1},[r{ptr},r14]{wb}")
            if dest!=8:
                self.emit("sadd16 r8,r8,r6","sadd16 r9,r9,r7")
        if end:
            self.emit("sxth r6,r8","sxth r7,r9","asr r8,r8,#16","asr r9,r9,#16",
                      "stmia r0!,{r6-r9}")
        else:
            self.emit("strd r8,r9,[r0],#16")
        if half is None:
            self.emit("subs r5,r5,#1")
        else:
            self.emit("ldr r14,[sp,#4]","cmp r0,r14")
        self.emit(f"bne row{p}")


@cache
def assembly(name):
    layout = LAYOUTS[name]
    code = Asm()
    # Go ARM ABI0 arguments at old sp+4,+8,+12,+16,+20:
    # dst, packed left, scratch, right, m. Save LR, reserve one end pointer.
    code.emit("str lr,[sp,#-8]!")
    if any(layout.halves):
        code.emit("ldr r0,[sp,#12]","ldr r4,[sp,#28]","add r4,r0,r4,lsl #4","str r4,[sp,#4]")
    col = 0
    for p,widths in enumerate(layout.widths):
        code.phase(layout,p,col)
        col += sum(widths)
    code.kind = "fixed"
    code.emit("ldr pc,[sp],#8")
    return code


@cache
def llvm_words(name):
    from pathlib import Path
    from subprocess import run
    from tempfile import TemporaryDirectory
    asm = assembly(name)
    with TemporaryDirectory() as tmp:
        obj,raw = str(Path(tmp)/"kernel.o"),str(Path(tmp)/"kernel.bin")
        run(["clang","-target","armv6-none-eabi","-mcpu=arm1176jzf-s","-c","-x","assembler",
             "-o",obj,"-"],input="\n".join(asm.lines)+"\n", text=True,check=True)
        run(["llvm-objcopy","-O","binary","--only-section=.text",obj,raw],check=True)
        words = Path(raw).read_bytes()
    require(len(words)==asm.words*4, "assembler expansion")
    lines = [op.strip() for op in asm.lines if op.startswith(" ")]
    for j,op in enumerate(lines):
        code = unpack_from("<I",words,4*j)[0]
        if op.startswith("ldrd") and op.endswith("!"):
            rt = 8 if op.startswith("ldrd r8") else 6
            require(code==0xe1ac00de | rt<<12, "indexed writeback encoding")
        if op.startswith("pkhbt"):
            require(code&0x0ff00ff0==0x06800010, "bridge encoding")
    code = tuple(v for v, in iter_unpack("<I",words))
    check_counts(name, code)
    return code


def check_counts(name, code):
    # Count a second time from actual A32 branches: backwards BNE after
    # decrementing r14 is a table loop. The others iterate over m rows.
    from four512_words import target
    fixed,per_row = len(code),0
    generators = rows = 0
    for i,word in enumerate(code):
        if word>>24!=0x1a:
            continue
        j = target(code,i,0x1a)
        require(0<j<i, "backward loop")
        body = i+1-j
        if code[i-1]==0xe25ee001:
            require(code[j-1]>>8==0xe3a0e0,"table count")
            fixed += ((code[j-1]&255)-1)*body
            generators += 1
        else:
            require(code[i-1] in (0xe2555001,0xe150000e), "row termination")
            fixed -= body
            per_row += body
            rows += 1
    count = assembly(name).count
    require(generators==rows==len(LAYOUTS[name].widths), "loop coverage")
    require((fixed,per_row)==(count["right"]+count["fixed"],count["rows"]), "branch cost")


def check_elf(elf):
    from four512_words import linked_words
    for name in GO_ORDER:
        addr, words = linked_words(elf,go_name(name))
        require(words==llvm_words(name),"linked symbol "+name)
        print("checked",name,hex(addr),len(words),"words")


GO_ORDER = ("tri4","tri2","delta4","delta2")


def go_name(name):
    return "tritDigit"+name.capitalize()+"ARM"


def go_instruction(op,word):
    """Map all scalar and control instructions to Go syntax. Emit explicit
    words only for the v6 packed instructions and doubleword operations."""
    import re
    cmd,*args = op.replace(", ",",").split(" ",1)
    a = args[0].replace(" ","").split(",") if args else []
    if cmd=="ldr" and a[1]=="[sp":
        offset = int(a[2][1:-1])
        slot = {4:"end-4(SP)",12:"dst+0(FP)",16:"a+4(FP)",20:"table+8(FP)",
                24:"b+12(FP)",28:"m+16(FP)"}[offset]
        return f"MOVW {slot},{a[0].upper()}"
    if cmd=="str":
        require(op=="str r4,[sp,#4]", "stack store")
        return "MOVW R4,end-4(SP)"
    if cmd in ("ldr","ldrh"):
        mov = "MOVW" if cmd=="ldr" else "MOVHU"
        return f"{mov}.P {a[2][1:]}({a[1][1:-1].upper()}),{a[0].upper()}"
    if cmd=="mov":
        return "MOVW "+a[1].upper().replace("#","$")+","+a[0].upper()
    if cmd in ("ldmia","stmia"):
        addr,regs = op.split(" ",1)[1].split(",",1)
        regs = regs.strip().replace("{","[").replace("}","]").replace(" ","").upper()
        addr = "("+addr[:-1].upper()+")"
        return "MOVM.IA.W "+(addr+","+regs if cmd=="ldmia" else regs+","+addr)
    if cmd in ("add","and","orr") and "ror" not in op:
        operand = a[2].upper().replace("#","$")
        if len(a)>3:
            m = re.fullmatch(r"(lsl|lsr)#(\d+)",a[3])
            require(m,"register shift")
            operand += ("<<" if m[1]=="lsl" else ">>")+m[2]
        return f"{cmd.upper()} {operand},{a[1].upper()},{a[0].upper()}"
    if cmd=="bne":
        return "BNE "+a[0]
    if cmd=="cmp":
        return "CMP "+a[1].upper()+","+a[0].upper()
    if cmd=="subs":
        return "SUB.S $1,"+a[0].upper()
    if cmd=="asr":
        return f"MOVW {a[1].upper()}->{a[2][1:]},{a[0].upper()}"
    return f"WORD ${word:#010x}"


def go_source():
    lines = [
        "// Code generated by python3 -B tools/trit_block_codec.py --emit-go. DO NOT EDIT.",
        "//go:build arm.6 && !purego && (!armprobe || digit3probe)",
        "", '#include "textflag.h"', "",
        "// R0/R1 are the destination and packed left. R3:R4 are packed words.",
        "// R5 is a row counter or the halfword pointer. R6:R7 are the fetched",
        "// lanes, R8:R9 the sum, R11 the mask, R12 the running address and R14",
        "// the byte offset. R2 is the table or pass one's extra seed pointer.",
        "// GEN3 starts with +X and writes two sums at a time. GEN2 starts with",
        "// +X+Y and writes three sums at a time. Both use signed halfword lanes.",
        "",
    ]
    known = {}
    for w in (2,3):
        code = Asm()
        code.updates(0,w,1)
        ops = [s.strip() for s in code.lines if s.startswith(" ")]
        sample = [s.strip() for s in assembly("delta2").lines if s.startswith(" ")]
        pos = sample.index(ops[0])
        raw = llvm_words("delta2")[pos:pos+len(ops)]
        require(sample[pos:pos+len(ops)]==ops,"generator block")
        parts = [go_instruction(s,v) for s,v in zip(ops,raw,strict=True)]
        lines.append(f"#define GEN{w} "+chr(92))
        for j in range(0,len(parts),3):
            lines.append("    "+"; ".join(parts[j:j+3])+("; "+chr(92) if j+3<len(parts) else ""))
        known[tuple(ops)] = "GEN"+str(w)
    lines.extend(["", "#define NEXT WORD $0xe1ac60de; WORD $0xe6188f16; WORD $0xe6199f17",
                  "#define READ WORD $0xe18c60de; WORD $0xe6188f16; WORD $0xe6199f17"])
    for name in GO_ORDER:
        lines.extend(["", f"TEXT ·{go_name(name)}(SB),NOSPLIT,$4-20"])
        ops = [s.strip() for s in assembly(name).lines[5:]]
        words = llvm_words(name)
        require(words[0]==0xe52de008 and words[-1]==0xe49df008,"frame")
        idx = at = 1
        while idx<len(ops)-1:
            op = ops[idx]
            if op.endswith(":"):
                lines.append(op)
                idx+=1
                continue
            count = 1
            for sequence,macro in known.items():
                if tuple(ops[idx:idx+len(sequence)])==sequence:
                    count,cmd = len(sequence),macro
                    break
            else:
                if words[at:at+3] in ((0xe1ac60de,0xe6188f16,0xe6199f17),
                                      (0xe18c60de,0xe6188f16,0xe6199f17)):
                    count,cmd = 3,"NEXT" if words[at]==0xe1ac60de else "READ"
                else:
                    cmd = go_instruction(op,words[at])
                    if cmd.startswith("WORD "):
                        cmd += " // "+op
            lines.append("    "+cmd)
            idx+=count
            at+=count
        require(at==len(words)-1,"Go macro coverage")
        lines.append("    RET")
    return "\n".join(lines)+"\n"


def check_go_asm():
    """Compare every emitted Go A32 word against the independent LLVM object."""
    import os
    import re
    from pathlib import Path
    from subprocess import check_output
    source = Path(__file__).resolve().parents[1]/"internal/indexpanel/trit_digits_arm.s"
    require(source.read_text()==go_source(),"stale generated Go assembler")
    root = check_output(["go","env","GOROOT"],text=True).strip()
    text = check_output(["go","tool","asm","-S","-p","fmatrix/internal/indexpanel",
                         "-I",root+"/pkg/include","-o",os.devnull,str(source)],
                        env=dict(os.environ,GOOS="linux", GOARCH="arm",GOARM="6"),text=True)
    programs = {}
    for row in text.splitlines():
        fn = re.match(r"\S+[.](\w+) STEXT ",row)
        if fn:
            name = fn[1]
            programs[name] = bytearray()
        raw = re.match(r"^\s*0x([0-9a-f]+) ((?:[0-9a-f]{2} ){4,16})",row)
        if raw:
            require(int(raw[1],16)==len(programs[name]),"Go listing gap")
            programs[name].extend(bytes.fromhex(raw[2]))
    require(set(programs)=={go_name(k) for k in GO_ORDER},"Go function set")
    for name in GO_ORDER:
        actual = tuple(v for v, in iter_unpack("<I",programs[go_name(name)]))
        for j,(x,y) in enumerate(zip(actual,llvm_words(name),strict=True)):
            require(x==y,f"{name} +0x{4*j:x}: Go 0x{x:08x} LLVM 0x{y:08x}")


def compare(c, audit=None):
    require(c.k==128 and 1<=c.m<=4096, "development shape")
    prices = {}
    hashes = {}
    for name,layout in LAYOUTS.items():
        data = encode(layout,c.rows)
        verify(c,layout,data)
        prices[name] = price(name,c.m)
        if audit is not None and name in GO_ORDER:
            from hashlib import sha256
            hashes[name] = sha256(data).digest()
    if audit is not None:
        audit.write(pack("<I",c.m))
        audit.write(bytes(v&255 for row in c.rows for v in row))
        audit.write(bytes(v&255 for row in c.b for v in row))
        for name in GO_ORDER:
            audit.write(hashes[name])
    return prices


def price(name,m):
    """Operand-independent count of A32 locations for the fused table/scan kernel."""
    require(1<=m<=4096,"row count")
    layout = LAYOUTS[name]
    cost = assembly(name).count
    scan = cost["fixed"]+cost["rows"]*m
    right = cost["right"]
    return dict(left=layout.planes[1]*m, table=layout.table, terms=m*sum(map(len,layout.widths)),
                scan=scan, right=right, total=right+scan, passes=len(layout.widths))


def small():
    yield make("empty","unit",[(0,)*128],47)
    yield make("ends","unit",[(-1,)*128,(1,)*128],48)
    yield make("mixed","unit",[tuple(((i*3+j)%7)%3-1 for j in range(128))
                                    for i in range(5)],49)


def main():
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--fixtures",action="store_true")
    cli.add_argument("--asm",action="store_true",help="assemble A32 text without executing it")
    cli.add_argument("--source",choices=LAYOUTS)
    cli.add_argument("--emit-go",action="store_true",help="print the generated Go assembler")
    cli.add_argument("--go",action="store_true",help="also compare Go packing and products")
    cli.add_argument("--elf",help="compare an already linked probe, without running it")
    args = cli.parse_args()
    if args.emit_go:
        print(go_source(),end="")
        return
    if args.source:
        print("\n".join(assembly(args.source).lines))
        return
    if args.asm:
        check_go_asm()
    if args.elf:
        check_elf(args.elf)
    for name,layout in LAYOUTS.items():
        code = assembly(name)
        if args.asm:
            llvm_words(name)
        print(name,"left/row",layout.planes[1],"table",layout.table,"passes",len(layout.widths),
              "A32",dict(code.count),"code_B",code.words*4)
    aggregate = {k:Counter() for k in LAYOUTS}
    n = 0
    from tempfile import TemporaryFile
    audit = TemporaryFile() if args.go else None
    for c in cases() if args.fixtures else small():
        n += 1
        for name,record in compare(c,audit).items():
            aggregate[name].update({k:record[k] for k in ("left","terms","scan","right","total")})
    print("inputs",n)
    for name,sums in aggregate.items():
        print(name,dict(sums))
    if audit is not None:
        import os
        from pathlib import Path
        from tempfile import TemporaryDirectory
        from subprocess import run
        with audit, TemporaryDirectory() as tmp:
            exe = str(Path(tmp)/"digit.test")
            run(["go","test","-c","-o",exe,"./internal/indexpanel"],
                cwd=Path(__file__).resolve().parents[1],check=True)
            audit.seek(0)
            run([exe,"-test.run","^TestTritDigitsAudit$"],env=dict(os.environ,FMATRIX_DIGITS=str(n)),
                stdin=audit,check=True)


if __name__=="__main__":
    main()
