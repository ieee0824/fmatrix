"""Model native three-column tails. No benchmark sampling or external data."""
from argparse import ArgumentParser
from collections import Counter
from functools import lru_cache
from pathlib import Path
from subprocess import check_output
import os
import re

import trit_variable_tail as base
from trit_variable_tail_one import current_price


def packets(m,k,mode):
    if m<8:
        return 0
    if k<=3:
        return 8 if m<16 else 16
    return 8 if mode=="direct" and k<=8 else 0


def tight(m,k,mode,size):
    """Dispatch, final overlapping rows and the short multiply."""
    q = (m+size-1)//size
    map_used = int(k in (2,3) and mode!="direct")
    if k==1:
        fixed = 16
        step = 5+3*(size//8)+size
    elif k<=3:
        fixed = 19+(k==3)+map_used
        step = 10+2*(k==3)+map_used+3*k*(size//8)+size
    else:
        extra = min(3,k-4)
        fixed = 15+3*extra+(k==8)
        step = 30+7*extra+4*(k==8)
    return fixed+step*q+7*(m%size!=0),q*size,32*map_used


def direct_cost(m,g,mm,dot):
    """Count instruction positions, including RET and odd-row adjustment."""
    if mm and m>=2:
        if g>16:
            fixed,pair = 92,83
        elif g==16:
            fixed,pair = 52,46
        elif g>8:
            fixed,pair = 52,53
        elif g==8:
            fixed,pair = 43,24
        elif g>4:
            fixed,pair = 46,33
        elif g==4:
            fixed,pair = 47,25
        elif g==3:
            fixed,pair = 50,33
        else:
            fixed,pair = 51,27
        q = (m+1)//2
        return fixed+pair*q+3+6*(m%2),2*q,"threeMM"
    if g>16:
        total = 65+m*(51 if dot else 77)
    else:
        dispatch = 3 if g>8 else 6 if g>4 else 9 if g>2 else 10
        loads = 4 if g>4 else 5 if g>2 else 2
        total = 37+dispatch+m*(loads+(29 if dot else 43))
    return total,m,"threeDot" if dot else "threeWide"


def pad_cost(k):
    if k<8:
        return 7+7*k
    q,r = divmod(k,16)
    setup = 8+5*q+int(q>0)+2*int(q>0 and r>0)
    return setup+4*(r>=8)+(7 if r%8 else 1)


def price(m,k,cap,direct=False,mm=True,dot=True,*,force=None):
    """Assembly positions and data movement for Mul3. Work lengths in bytes."""
    mode = force or ("direct" if direct else None)
    row = base.price(m,k,cap,mode)
    mode,g = row["mode"],row["peak"]
    assert mode in ("four","five","direct")
    size = packets(m,k,mode)
    row.update(active_table=row["table"],right_temp=0,map_read=0,
               stack_rhs_read=0,stack_rhs_write=0,rhs=3*k,left_read=row["left"],
               short=bool(size),packet=size)
    if size:
        count,rows,lut = tight(m,k,mode,size)
        row.update(kernel="shortThree" if k<=3 else "smallThree",
                   active_table=0,terms=0,build=0,passes=1,map_read=lut,
                   left_read=g*rows,table_read=0,table_write=0,read=0,write=12*rows,
                   right=0,scan=count)
    elif mode=="direct":
        count,rows,kernel = direct_cost(m,g,mm,dot)
        rhs_copy = 3*(k-64 if k>64 else k)
        row.update(kernel=kernel,left_read=rows*(1<<(g-1).bit_length()),
                   read=0,write=12*rows,right_temp=192,stack_rhs_read=192,
                   stack_rhs_write=rhs_copy,right=0,scan=count)
    else:
        final = base.partition(k,cap,mode)[-1]
        # finishThree lacks the mask branch and always writes real triples.
        shorter = 1+int(not final[-1].shared and len(final) in (1,2,3,6))
        padded = k if k<8 else (k+7)//8*8
        row.update(kernel="finishThree",right_temp=508,rhs=3*padded,
                   stack_rhs_write=4*padded,stack_rhs_read=4*k,
                   write=row["write"]-4*m,right=row["right"]+pad_cost(k),
                   scan=row["scan"]+m-shorter)
    row.update(total=row["right"]+row["scan"],score=row["right"]+row["scan"])
    return row


def compare(m,k,cap,direct=False,mm=True,dot=True):
    """Contiguous first nonzero tile. No charge here for Go instructions."""
    three = price(m,k,cap,direct,mm,dot)
    one,two,four = (current_price(m,k,cap,n,direct,dot) for n in (1,2,4))
    return dict(three=three["total"],split=one["total"]+two["total"],
                padded=four["total"],three_C=three["read"]+three["write"],
                split_C=one["read"]+one["write"]+two["read"]+two["write"]+24*m,
                padded_C=four["read"]+four["write"]+24*m,
                split_scratch=12*m+3*k,padded_scratch=16*m+4*k)


def listing():
    root = Path(check_output(["go","env","GOROOT"],text=True).strip())
    code = {}
    for path in sorted((base.ROOT/"internal/trittail").glob("three*_arm64.s")):
        text = check_output(["go","tool","asm","-S","-I",str(root/"pkg/include"),
                             "-o",os.devnull,str(path)],cwd=base.ROOT,text=True,
                            env=dict(os.environ,GOOS="linux",GOARCH="arm64"))
        for line in text.splitlines():
            if " STEXT " in line:
                name = line.split()[0].split(".")[-1]
                code[name] = []
                continue
            row = re.match(r"\s*0x([0-9a-f]+)\s+\d+\s+\(.+?\)\s+(\S+)\s*(.*)",line)
            if not row or row[2] in ("TEXT","FUNCDATA","PCDATA"):
                continue
            assert int(row[1],16)==4*len(code[name])
            code[name].append((row[2],tuple(row[3].split(", "))))
    return code


def trace(code,name,**params):
    reg,h = Counter(),Counter()
    pc = flags = 0
    while True:
        op,x = code[name][pc]
        h["commands"] += 1
        assert h["commands"]<250000
        pc += 1
        jump = False
        if op=="RET":
            break
        if op=="MOVD" and "(FP)" in x[0]:
            reg[x[1]] = params.get(x[0].split("+")[0].split("(")[0],0)
        elif op=="MOVD" and x[0]=="ZR":
            reg[x[1]] = 0
        elif op=="CMP" or op=="CMN":
            flags = reg[x[1]]+(-1 if op=="CMP" else 1)*int(x[0][1:])
        elif op in ("SUBS","SUB") and len(x)==2 and x[0].startswith("$"):
            reg[x[1]] -= int(x[0][1:])
            if op=="SUBS":
                flags = reg[x[1]]
        elif op in ("BEQ","BNE","BGT","BGE","BLT","BLE","BHS","BLO","JMP"):
            jump = dict(BEQ=flags==0,BNE=flags!=0,BGT=flags>0,BGE=flags>=0,BLT=flags<0,
                        BLE=flags<=0,BHS=flags>=0,BLO=flags<0,JMP=True)[op]
        elif op in ("CBZ","CBNZ"):
            jump = (reg[x[0]]==0)==(op=="CBZ")
        elif op in ("TBZ","TBNZ"):
            jump = (reg[x[1]]&(1<<int(x[0][1:]))==0)==(op=="TBZ")
        elif op.startswith("VST"):
            if name=="padThree":
                h["stack_rhs_write"] += 32 if ".B8" in x[0] else 64
            else:
                h["write"] += int(x[-1].split("(")[0])
        elif op=="VLD3R.P":
            h["rhs"] += 3
        elif op in ("VLD3.P","VLD3"):
            key = "stack_rhs_read" if "(R3)" in x[0] else "rhs"
            h[key] += 24 if ".B8" in x[1] else 48
        elif op=="VLD1":
            h["map_read"] += 32
        elif op=="VLD2.P":
            h["left_read"] += 16
        elif op=="MOVW.P":
            h["stack_rhs_write"] += 4
        elif op.startswith("FMOVD") and x[0].startswith("F"):
            h["write"] += 8
        elif op=="MOVD" and "(" not in x[0]:
            reg[x[1]] = reg[x[0]]
        elif op.startswith(("FMOV","FLDP","MOV")):
            size = dict(FMOVD=8,FMOVQ=16,FLDPQ=32,MOVBU=1,MOVHU=2,MOVWU=4,
                        MOVD=8,FMOVS=4)[op.split(".")[0]]
            key = "left_read"
            if name=="padThree":
                key = "rhs"
            elif name=="finishThree" and size==8:
                key = "read" if "(R1)" in x[0] else "table_read"
            h[key] += size
        else:
            assert op.startswith("V") or op in ("ADD","SUB","AND","ORR","LSR","WORD"),(op,x)
        if jump:
            pc = int(x[-1])//4
    return h


def audit_code():
    code = listing()
    original = base.listing()

    @lru_cache(maxsize=None)
    def run(name,*args):
        if name in original:
            return base.trace(original,name,**dict(args))
        return trace(code,name,**dict(args))

    def asm(name,**kw):
        return run(name,*kw.items()).copy()

    def check(target,data):
        for key in ("commands","read","write","rhs","left_read","table_read","table_write",
                    "stack_rhs_read","stack_rhs_write","map_read"):
            expected = target["total" if key=="commands" else key]
            assert data[key]==expected,(key,data[key],expected,target)

    for k in range(1,128):
        for m in (1,2,3,7,8,9,15,16,17,32,33):
            for mm,dot in ((True,True),(False,True),(False,False)):
                target = price(m,k,2048,True,mm,dot)
                kernel = target["kernel"]
                if target["short"]:
                    data = asm(kernel,m=m,k=k,lut=0)
                else:
                    data = asm(kernel,m=m,groups=(k+3)//4)
                    copied = 3*(k-64 if k>64 else k)
                    data["rhs"] += copied
                    data["stack_rhs_write"] += copied
                check(target,data)
    for k in range(1,9):
        for m in (*range(8,33),509,4096):
            for mode in ("direct","four") if k<=3 else ("direct",):
                target = price(m,k,2048,force=mode)
                check(target,asm(target["kernel"],m=m,k=k,lut=int(mode!="direct")))
    for k in range(1,128):
        for m in (1,5):
            for cap in (2048,4096):
                for mode in ("four","five"):
                    target = price(m,k,cap,force=mode)
                    data = asm("padThree",k=k)
                    stages = base.partition(k,cap,mode)
                    for i,groups in enumerate(stages):
                        for g in groups:
                            built = (asm("makeSubsets",width=g.width,shared=1)
                                     if g.shared else asm("makeTernary",width=g.width))
                            built["stack_rhs_read"] = built.pop("rhs")
                            data += built
                        mix = groups[-1].shared
                        flags = int(i>0)+4*(mode=="five")
                        kernel = "finishThree" if i+1==len(stages) else "scan"
                        costs = asm(kernel,m=m,count=len(groups)-mix,flags=flags,
                                    extra=groups[-1].offset if mix else 0)
                        if kernel=="scan":
                            costs["left_read"] = costs.pop("left")
                        data += costs
                    check(target,data)
    print("A64", {name:len(v) for name,v in code.items()})


def right_packet(b,g):
    """One or two packets, laid out as four fields by three column vectors."""
    width = 1<<(g-1).bit_length()
    h = width//2
    zero = (0,0,0)
    padded = b[:4*h]+(zero,)*(4*(width-g))+b[4*h:]+(zero,)*(4*g-len(b))
    assert len(padded)==4*width
    return tuple(tuple(tuple(row[c] for row in padded[t+d:t+64:4]) for c in range(3))
                 for t in range(0,4*width,64) for d in range(4))


def direct_row(code,right):
    """Reproduce aligned and repeated-byte input packets independently."""
    size = 1<<(len(code)-1).bit_length()
    h = size//2
    a = code[:h]+code[-h:] if h else code
    assert len(a)==size
    columns = [0,0,0]
    for i,t in enumerate(right):
        field = i%4
        data = a[16*(i//4):16*(i//4+1)]
        values = [(0,1,2,-1)[(x>>(2*field))&3] for x in data]
        assert 2 not in values
        for d in range(3):
            columns[d] += sum(x*y for x,y in zip(values,t[d],strict=True))
    return tuple(columns)


def table_rows(data,b,m,k,cap,mode,slots):
    """Use exactly 3m output words. Refuse to overwrite an unread partial."""
    tab = [None]*slots
    dst = [None]*(3*m)
    stages = base.partition(k,cap,mode)
    at = 0
    for j,groups in enumerate(stages):
        for g in sorted(reversed(groups),key=lambda x:x.shared):
            radix = 2 if g.shared else 3
            origin = tab[g.offset] if g.shared else (0,0,0)
            for q in range(int(g.shared),g.length):
                v = tuple((0,1,-1)[(q//(radix**d))%radix] for d in range(g.width))
                tab[g.offset+q] = tuple(origin[c]+sum(x*b[g.first+d][c]
                                        for d,x in enumerate(v)) for c in range(3))
        for i in range(m):
            pos = m+2*i
            acc = list(dst[pos]) if j else [0,0,0]
            for g in groups:
                q = data[at]
                at += 1
                if g.shared:
                    term = tuple(x-y for x,y in zip(tab[g.offset+(q&15)],tab[g.offset+(q>>4)],strict=True))
                else:
                    term = tab[g.origin+q]
                for c in range(3):
                    acc[c] += term[c]
            assert max(map(abs,acc))<=128*k
            if j+1<len(stages):
                # A tuple represents one 8 B packed sum occupying two words.
                dst[pos:pos+2] = [tuple(acc),"second"]
            else:
                assert 3*i+2<pos+2
                dst[3*i:3*i+3] = acc
    assert at==len(data)
    return tuple(tuple(dst[3*i:3*i+3]) for i in range(m))


def audit_products():
    count = 0
    for k in range(1,128):
        for m in (1,17):
            rows,b4 = base.samples(m,k)
            b = tuple(tuple(r[:3]) for r in b4)
            want = tuple(tuple(sum(x*y[c] for x,y in zip(row,b,strict=True))
                               for c in range(3)) for row in rows)
            for cap in (2048,4096):
                for mode in ("direct","four","five"):
                    data = base.encode(rows,cap,mode)
                    assert len(data)<=m*((k+3)//4)
                    if mode=="direct":
                        g = (k+3)//4
                        packet = right_packet(b,g)
                        got = tuple(direct_row(data[i*g:(i+1)*g],packet) for i in range(m))
                    else:
                        slots = base.price(m,k,cap,mode)["table"]//8
                        got = table_rows(data,b,m,k,cap,mode,slots)
                    assert got==want,(m,k,cap,mode)
                    count += 1
    print(count,"synthetic wire and arithmetic checks")


def main():
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--rows",type=int,default=509)
    cli.add_argument("--cap",type=int,choices=(2048,4096),default=4096)
    options = cli.parse_args()
    audit_code()
    audit_products()
    print("k pack-3 pack-2+1 pack-4 direct-3 direct-2+1 direct-4")
    for k in (1,2,3,4,5,8,9,12,13,16,17,24,27,28,31,32,33,47,63,64,65,95,96,111,127):
        both = [compare(options.rows,k,options.cap,d) for d in (False,True)]
        print(k,*(p[key] for p in both for key in ("three","split","padded")))


if __name__=="__main__":
    main()
