"""One-, two- and four-column prices for a shared three-valued tail."""
from argparse import ArgumentParser
from collections import Counter
from functools import lru_cache
from pathlib import Path
from subprocess import check_output
import os
import re

from trit_variable_tail import (ROOT, encode, partition, price as four_price,
                                samples, stage_cost as four_stage_cost)


def direct_cost(groups,dot=True):
    if groups>16:
        return (11,30 if dot else 41)
    if groups>8:
        return (13,20 if dot else 27)
    if groups>4:
        return (16,20 if dot else 27)
    if groups>2:
        return (19,21 if dot else 28)
    return (20,18 if dot else 25)


def stage_cost(mode,n,previous,mixed):
    order = (3,6,1,2) if mixed else (3,6,1,2,4,5,7)
    dispatch = 2*min(order.index(n)+1,len(order)-1)
    setup = 15+2*(mode=="five")+mixed+dispatch
    return setup,3*n+2+7*mixed+2*previous


def price(m,k,tableBytes,direct=False,dot=True):
    """Original one-column comparison, before short-row vectorization."""
    old = four_price(m,k,tableBytes,"direct" if direct else None)
    mode,p = old["mode"],old["passes"]
    row = dict(mode=mode,left=old["left"],table=4*((old["table"]//8+1)//2),
               terms=old["terms"],passes=p,build=old["build"],read=4*m*(p-1),
               write=4*m*p,mixed=old["mixed"],peak=old["peak"],rhs=k,
               table_read=2*old["terms"],table_write=2*old["build"],
               left_read=old["left"],right_temp=0,stack_rhs_read=0)
    right = scan = 0
    if mode=="direct":
        g = old["peak"]
        fixed,slope = direct_cost(g,dot)
        row.update(left_read=m*(1<<(g-1).bit_length()),right_temp=64,stack_rhs_read=64)
        scan = fixed+m*slope
    else:
        assert mode in ("four","five")
        for i,groups in enumerate(partition(k,tableBytes,mode)):
            mixed = groups[-1].shared
            for x in groups:
                if x.shared:
                    right += (0,10,17,28,34)[x.width]
                    row["table_read"] += 2+16*(x.width==4)
                else:
                    right += (0,11,26,42,86,212)[x.width]
            fixed,slope = stage_cost(mode,len(groups)-mixed,i!=0,mixed)
            scan += fixed+m*slope
    row.update(right=right,scan=scan,total=right+scan,score=right+scan)
    return row


def two_direct_cost(groups,dot):
    if groups>16:
        return 29,40 if dot else 62
    if groups>8:
        return 22,26 if dot else 40
    if groups>4:
        return 25,26 if dot else 40
    if groups>2:
        return 28,27 if dot else 41
    return 29,24 if dot else 38


def two_price(m,k,cap,mode,dot):
    row = four_price(m,k,cap,mode)
    p = row["passes"]
    row.update(table=row["table"]//2,rhs=2*k,read=4*m*(p-1),write=4*m*(p+1),
               table_read=4*(row["terms"]+row["mixed"]),table_write=4*row["build"],
               left_read=row["left"],right_temp=0,stack_rhs_read=0)
    right = scan = 0
    if mode=="direct":
        g = row["peak"]
        fixed,slope = two_direct_cost(g,dot)
        row.update(left_read=m*(1<<(g-1).bit_length()),right_temp=128,stack_rhs_read=128)
        scan = fixed+m*slope
    else:
        assert mode in ("four","five")
        for i,groups in enumerate(partition(k,cap,mode)):
            mixed = groups[-1].shared
            for group in groups:
                if group.shared:
                    right += {3:21,4:26}[group.width]
                else:
                    right += (0,13,27,41,81,190)[group.width]
            fixed,slope = four_stage_cost(mode,len(groups)-mixed,i!=0,i==p-1,mixed)
            scan += fixed-1+m*slope  # no mask-only branch in scanTwo
    row.update(right=right,scan=scan,total=right+scan,score=right+scan)
    return row


def current_price(m,k,cap,n=1,direct=False,dot=True):
    """A64 operand bytes and instruction positions of Mul1, Mul2 or Mul4.

    table is the advertised workspace. active_table discounts unused padding
    or the short path's bypass. map_read is the immutable trit conversion LUT.
    """
    assert n in (1,2,4)
    old = four_price(m,k,cap,"direct" if direct else None)
    mode = old["mode"]
    if n==1:
        row = price(m,k,cap,direct,dot)
    elif n==2:
        row = two_price(m,k,cap,mode,dot)
    else:
        row = dict(old,left_read=old["left"],right_temp=0,stack_rhs_read=0)
    row.update(short=False,active_table=n*old["table"]//4,map_read=0)
    if m>=16 and k<=3 and mode!="masks":
        packets = (m+15)//16
        lut = int(k>1 and mode!="direct")
        store = {1:5,2:12,4:20}[n]
        if k==1:
            fixed,packet = 14,5+2*n+store
        else:
            fixed = 17+(k==3)+lut
            packet = 10+2*(k==3)+lut+2*n*k+store
        scan = fixed+packet*packets+6*(m%16!=0)
        row.update(short=True,active_table=0,terms=0,passes=1,build=0,
                   read=0,write=4*n*16*packets,left_read=16*packets,
                   right_temp=0,stack_rhs_read=0,rhs=n*k,map_read=32*lut,
                   table_read=0,table_write=0,right=0,scan=scan,total=scan,score=scan)
    return row


def listing():
    code = {}
    root = Path(check_output(["go","env","GOROOT"],text=True).strip())
    for source in ("one_arm64.s","one_table_arm64.s","two_arm64.s",
                   "two_table_arm64.s","short_arm64.s"):
        text = check_output(["go","tool","asm","-S","-I",str(root/"pkg/include"),"-o",os.devnull,
                             "internal/trittail/"+source],cwd=ROOT,text=True,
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


def trace(code,name,**args):
    counts,reg = Counter(),Counter()
    pc = delta = 0
    direct = name in ("oneDot","oneWide","twoDot","twoWide")
    while True:
        op,x = code[name][pc]
        counts["commands"] += 1
        assert counts["commands"]<100000
        pc += 1
        branch = False
        if op=="RET":
            break
        if op=="MOVD" and "(FP)" in x[0]:
            reg[x[1]] = args.get(x[0].split("+")[0].split("(")[0],0)
        elif op in ("CMP","CMN"):
            delta = reg[x[1]]+(-1 if op=="CMP" else 1)*int(x[0][1:])
        elif op=="SUBS" or op=="SUB" and len(x)==2:
            reg[x[1]] -= int(x[0][1:])
            delta = reg[x[1]]
        elif op=="MOVD" and x[0]=="ZR":
            reg[x[1]] = 0
        elif op in ("BEQ","BNE","BGT","BLE","BGE","JMP"):
            branch = dict(BEQ=delta==0,BNE=delta!=0,BGT=delta>0,
                          BLE=delta<=0,BGE=delta>=0,JMP=True)[op]
        elif op in ("TBZ","TBNZ"):
            branch = (op=="TBZ")==((reg[x[1]]&(1<<int(x[0][1:])))==0)
        elif op in ("CBNZ","CBZ"):
            branch = (op=="CBNZ")==bool(reg[x[0]])
        elif op in ("VLD4","VLD4.P"):
            counts["stack_rhs_read" if "(R3)" in x[0] else "rhs"] += 64
        elif name.startswith("short"):
            if op in ("VLD1R.P","VLD2R.P","VLD4R.P"):
                counts["rhs"] += int(x[0].split("(")[0])
            elif op=="VLD1":
                counts["map_read"] += 32
            elif op=="FMOVQ.P":
                counts["left_read"] += 16
            elif op.startswith("VST"):
                counts["write"] += int(x[-1].split("(")[0])
        elif direct:
            if op in ("MOVBU.P","MOVHU.P","MOVHU","MOVWU","MOVD","FMOVS","FMOVD","FMOVQ"):
                counts["left_read"] += {"MOVBU":1,"MOVHU":2,"MOVWU":4,"MOVD":8,
                                        "FMOVS":4,"FMOVD":8,"FMOVQ":16}[op.split(".")[0]]
            elif op in ("FMOVS.P","FMOVD.P"):
                counts["write"] += 4 if op=="FMOVS.P" else 8
        elif name=="scanTwo":
            if op in ("MOVBU","MOVBU.P"):
                counts["left_read"] += 1
            elif op in ("FMOVS","FMOVS.P","FMOVD.P"):
                key = "read" if "(R1)" in x[0] else "table_read" if "(" in x[0] else "write"
                counts[key] += 8 if op=="FMOVD.P" else 4
        elif name in ("makeTwoTernary","makeTwoExtra"):
            if op=="VLD1R.P":
                counts["rhs"] += 2
            elif op.startswith(("FMOV","FSTP")):
                key = "table_read" if "(R0)" in x[0] else "table_write"
                counts[key] += {"FMOVS":4,"FMOVD":8,"FMOVQ":16,"FSTPQ":32}[op.split(".")[0]]
        elif name=="scanOne":
            if op in ("MOVBU","MOVBU.P"):
                counts["left_read"] += 1
            elif op=="MOVH":
                counts["table_read"] += 2
            elif op=="MOVW":
                counts["read"] += 4
            elif op=="MOVW.P":
                counts["write"] += 4
        elif op=="MOVB":
            counts["rhs"] += 1
        elif op in ("MOVH","MOVH.P","FMOVQ.P","FMOVQ"):
            key = "table_read" if "(R0)" in x[0] else "table_write"
            counts[key] += 16 if op.startswith("F") else 2
        if branch:
            pc = int(x[-1])//4
    return counts


def audit_code():
    code = listing()

    @lru_cache(maxsize=None)
    def term(name,*params):
        return trace(code,name,**dict(params))

    def run(name,**kw):
        return term(name,*kw.items())

    seen = set()
    for m in (*range(16,34),509,4096):
        for k in (1,2,3):
            for n,name in ((1,"shortOne"),(2,"shortTwo"),(4,"shortFour")):
                for direct in (False,True):
                    target = current_price(m,k,2048,n,direct)
                    data = run(name,m=m,k=k,lut=int(target["mode"]!="direct"))
                    check(data,target)
                    assert data["map_read"]==target["map_read"]
    for m in (1,3):
        for k in range(1,128):
            for n,dot,name in ((1,True,"oneDot"),(1,False,"oneWide"),
                               (2,True,"twoDot"),(2,False,"twoWide")):
                target = current_price(m,k,2048,n,True,dot)
                data = run(name,m=m,groups=(k+3)//4).copy()
                data["rhs"] += n*(k-(64 if k>64 else 0))
                check(data,target)
            for cap in (2048,4096):
                for mode in ("four","five"):
                    data = Counter()
                    target = four_price(m,k,cap,mode)
                    right = scan = 0
                    for i,groups in enumerate(partition(k,cap,mode)):
                        for g in groups:
                            data += run("oneExtra" if g.shared else "oneTernary",width=g.width)
                            right += (0,10,17,28,34)[g.width] if g.shared else (0,11,26,42,86,212)[g.width]
                        mixed = groups[-1].shared
                        n = len(groups)-mixed
                        flags = int(i!=0)+2*(mode=="five")
                        extra = groups[-1].offset if mixed else 0
                        data += run("scanOne",m=m,count=n,flags=flags,extra=extra)
                        seen.add((n,flags,extra))
                        x,y = stage_cost(mode,n,i!=0,mixed)
                        scan += x+y*m
                    target = dict(total=right+scan,read=4*m*(len(partition(k,cap,mode))-1),
                                  write=4*m*len(partition(k,cap,mode)),left_read=target["left"],
                                  rhs=k,stack_rhs_read=0,table_write=2*target["build"],
                                  table_read=2*target["terms"]+2*mixed+16*(mixed and groups[-1].width==4))
                    check(data,target)
                    two = Counter()
                    stages = partition(k,cap,mode)
                    for i,groups in enumerate(stages):
                        for g in groups:
                            two += run("makeTwoExtra" if g.shared else "makeTwoTernary",width=g.width)
                        mixed = groups[-1].shared
                        flags = int(i!=0)+2*(i==len(stages)-1)+4*(mode=="five")
                        extra = groups[-1].offset if mixed else 0
                        two += run("scanTwo",m=m,count=len(groups)-mixed,flags=flags,extra=extra)
                    check(two,two_price(m,k,cap,mode,True))
    print("A64", {name:len(values) for name,values in code.items()},len(seen),"scalar selector paths")


def check(counts,row):
    for key in ("left_read","table_read","table_write","rhs","stack_rhs_read","read","write","commands"):
        expected = row["total" if key=="commands" else key]
        assert counts[key]==expected, (key,expected,counts[key],row)


def verify(rows,b,cap,direct):
    """Reproduce every scalar, including both copies of an overlapped left byte."""
    m,k = len(rows),len(b)
    p = price(m,k,cap,direct)
    mode = p["mode"]
    data = encode(rows,cap,mode)
    result = [0]*m
    if mode=="direct":
        g = p["peak"]
        packet = 1<<(g-1).bit_length()
        half = packet//2
        raw = list(b)+[0]*(4*g-k)
        padded = raw[:4*half]+[0]*(4*(packet-g))+raw[4*half:]
        for i in range(m):
            a = data[g*i:g*(i+1)]
            duplicate = a[:half]+a[g-half:] if half else a
            assert len(duplicate)==packet and len(padded)==4*packet
            for j,x in enumerate(duplicate):
                for lane in range(4):
                    digit = (x>>(2*lane))&3
                    assert digit!=2
                    result[i] += (digit if digit<2 else -1)*padded[4*j+lane]
    else:
        tab = [None]*(p["table"]//2)
        at = 0
        for groups in partition(k,cap,mode):
            for group in sorted(reversed(groups),key=lambda x:x.shared):
                q = group.offset
                radix = 2 if group.shared else 3
                origin = tab[q] if group.shared else 0
                for j in range(int(group.shared),group.length):
                    tab[q+j] = origin + sum((0,1,-1)[(j//(radix**d))%radix]*b[group.first+d]
                                            for d in range(group.width))
            for i in range(m):
                for g in groups:
                    x = data[at]
                    at += 1
                    if g.shared:
                        result[i] += tab[g.offset+(x&15)]-tab[g.offset+(x>>4)]
                    else:
                        result[i] += tab[g.origin+x]
        assert at==len(data)
    assert result==[sum(x*y for x,y in zip(row,b,strict=True)) for row in rows]
    assert max(map(abs,result))<=128*k


def main():
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--rows",type=int,default=512)
    args = cli.parse_args()
    audit_code()
    n = 0
    for k in range(1,128):
        for m in (1,73):
            rows,right = samples(m,k)
            b = [r[2] for r in right]
            for cap in (2048,4096):
                for direct in (False,True):
                    verify(rows,b,cap,direct)
                    n += 1
    print(n,"shared or fixed two-bit plans")
    print("n k shared-2K shared-4K direct-dot direct-wide")
    opts = [(2048,False,True),(4096,False,True),(4096,True,True),(4096,True,False)]
    for n in (1,2,4):
        for k in (1,2,3,4,5,15,16,27,28,63,64,65,96,125,126,127):
            print(n,k,*(current_price(args.rows,k,cap,n,d,dot)["total"] for cap,d,dot in opts))
    print("old scalar k shared-2K shared-4K direct-dot direct-wide")
    for k in (1,2,3,4,5,15,16,27,28,63,64,65,96,125,126,127):
        print(k,*(price(args.rows,k,*opt)["total"] for opt in opts))


if __name__=="__main__":
    main()
