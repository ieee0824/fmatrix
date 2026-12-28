"""A64 I8MM execution and traffic model of tritspan's six- and eight-column readers.

Use --asm for a local assembler audit. No timing, QEMU or matrix files.
"""
from argparse import ArgumentParser
from collections import Counter
from hashlib import sha256
from itertools import product
import os
from pathlib import Path
import re
from struct import pack, iter_unpack, unpack
from subprocess import check_output

from armprobe.report import require
import trit_span

ROOT = Path(__file__).resolve().parents[1]


def assembly():
    inc = Path(check_output(["go","env","GOROOT"],text=True).strip())/"pkg/include"
    listing = check_output(["go","tool","asm","-p","fmatrix/internal/tritspan",
                            "-I",str(inc),"-S","-o",os.devnull,
                            str(ROOT/"internal/tritspan/wide_arm64.s")],
                           text=True,env=dict(os.environ,GOARCH="arm64"))
    result = {}
    for line in listing.splitlines():
        match = re.match(r"\S+[.](\w+) STEXT ",line)
        if match:
            name = match[1]
            require(name not in result,"duplicate symbol")
            result[name] = bytearray()
        raw = re.match(r"^\s*0x([0-9a-f]+) ((?:[0-9a-f]{2} ){4,16})",line)
        if raw:
            require(len(result[name])==int(raw[1],16),"listing gap")
            result[name].extend(bytes.fromhex(raw[2]))
    require(set(result)=={"spanWide6","spanWide8"},"symbols")
    return {k:[x for x, in iter_unpack("<I",raw)] for k,raw in result.items()}


def price(m,k,n):
    """A64 positions, including row remainders and one right transpose."""
    if m<1 or k<128 or k%128 or k>(2**31-1)//128 or n not in (4,6,8):
        raise ValueError("shape")
    q,r = divmod(m,16)
    e,r = divmod(r,8)
    p,s = divmod(r,2)
    u = k//32
    if n==4:
        v = trit_span.price(m,k)
        # spanMM includes the entry and an integrated transpose.
        right = 8+16*u
        scan = v["total"]-right
    elif n==6:
        right = 6+42*(k//64)
        scan = 14+q*(55+130*u)+e*(28+70*u)+p*(10+26*u)+s*(8+26*u)
    else:
        right = 6+50*(k//64)
        scan = 14+q*(83+172*u)+e*(39+86*u)+p*(11+30*u)+s*(9+30*u)
    reads = q*(2 if n==8 else 1)+e+p+s
    return dict(total=right+scan,right=right,scan=scan,left=m*k//4,table=n*k,
                a_read=m*k//4,b_read=n*k*reads,write=4*m*n,mac=((m+1)//2)*(n//2)*(k//8),
                vmls=(2*q+e)*3*(n//2),vshift=(2*q+e)*12*u+(p+s)*7*u,
                a_load=(q*(8 if n==8 else 4)+4*e+p+s)*u,b_load=reads*4*u)


def signed(x,bits=8):
    return (x+(1<<(bits-1)))%(1<<bits)-(1<<(bits-1))


def fixture(m,k,n):
    rows = [tuple((97*i+19*(i//11)+21*(i%31))%251%3-1 for i in range(r*k,(r+1)*k))
            for r in range(m)]
    b = [signed(115*i+29*(i%13)-128) for i in range(k*n)]
    right = bytes(b[(t+r)*n+c]&255 for t in range(0,k,8) for c in range(n) for r in range(8))
    left = bytearray()
    start = 0
    while m-start>=8:
        h = 16 if m-start>=16 else 8
        for t in range(0,k,8):
            for base in range(start,start+h,8):
                for first in (base,base+1):
                    for j in range(t,t+8):
                        val = sum(rows[first+2*r][j]<<(6-2*r) for r in range(4))
                        left.append(val&255)
        start += h
    for pos in range(start,m,2):
        for t in range(0,k,32):
            for r in range(pos,min(m,pos+2)):
                for j in range(t,t+8):
                    left.append(sum((rows[r][j+8*a]&3)<<(6-2*a) for a in range(4)))
    values = [sum(x*y for x,y in zip(row,b[c::n])) for row in rows for c in range(n)]
    require(len(left)==m*k//4,"left size")
    return bytes(left),right,pack(f"<{m*n}i",*values)


def check_digest():
    h = sha256()
    for m,n in product((1,2,7,8,9,10,15,16,17,23,31,32,33,79,80,81,509),(4,6,8)):
        for part in fixture(m,128*(1+m%3),n):
            h.update(part)
    require(h.hexdigest()=="5ee90f8b24311f0f99d7385f0c3bebe66e67db9b34bf70631a18a426fbf24046",
            "Go digest")
    print("Go and Python compressed left, right and result digest",h.hexdigest())


def words(v):
    return unpack("<4i",v)


def lanes(values):
    return pack("<4I",*(v&0xffffffff for v in values))


def trace(code,m,k,n):
    """Execute the emitted subset of A64 instructions, tracking every load."""
    left,right,want = fixture(m,k,n)
    out = bytearray()
    stats = Counter()
    seen = set()
    g = [0]*32
    g[3],g[4] = m,k
    v = [bytes([0xaa])*16 for _ in range(32)]
    pc = flag = 0
    while True:
        require(0<=pc<len(code) and stats["scan"]<200000,"control flow")
        seen.add(pc)
        ins = code[pc]
        op = ins&0xffe0fc00
        d,x,r = ins&31,(ins>>5)&31,(ins>>16)&31
        top = ins>>24
        step = pc+1
        stats["scan"] += 1
        if ins==0xd65f03c0:
            break
        if top==0xf9:
            require(x==31 and d<5 and ins>>10&4095==d+1,"arguments")
        elif ins in (0xb27e03e7,0xb27b03e8,0xb27c03e8):
            g[d] = {0xb27e03e7:4,0xb27b03e8:32,0xb27c03e8:16}[ins]
        elif ins==0x4e040cff:
            v[31] = lanes([g[7]]*4)
        elif top==0xf1:
            flag = g[x]-(ins>>10&4095)
            if d!=31:
                g[d] = flag
        elif top==0x54:
            condition = {1:flag!=0,2:flag>=0,3:flag<0}[ins&15]
            if condition:
                step = pc+signed(ins>>5,19)
        elif top==0x36:
            if not g[d]&(1<<(ins>>19&31)):
                step = pc+signed(ins>>5,14)
        elif top==0xb4:
            if g[d]==0:
                step = pc+signed(ins>>5,19)
        elif ins>>26==5:
            step = pc+signed(ins,26)
        elif top in (0x91,0xd1):
            g[d] = g[x]+(1 if top==0x91 else -1)*(ins>>10&4095)
        elif op==0xaa000000 and x==31:
            g[d] = g[r]
        elif ins==0xd345fc86:
            g[6] = g[4]>>5
        elif ins&0xffffffe0==0x4f00e400:
            v[d] = bytes(16)
        elif ins in (0xacc16438,0x3cc10430,0xfc408430,0x4cc87030):
            size = {0xacc16438:32,0xfc408430:8}.get(ins,16)
            start = g[1]
            require(0<=start<=len(left)-size,"left bounds")
            for j in range(0,size,16):
                v[d+j//16] = left[start+j:start+min(j+16,size)].ljust(16,b"\0")
            g[1] += g[8] if ins==0x4cc87030 else size
            stats["a_load"] += 1
            stats["a_read"] += size
        elif ins in (0x4cdf60bc,0x4cdf20b8):
            start = g[5]
            size = 48 if ins==0x4cdf60bc else 64
            require(0<=start<=len(right)-size and size==8*n,"right bounds")
            for j in range(0,size,16):
                v[d+j//16] = right[start+j:start+j+16]
            g[5] += size
            stats["b_load"] += 1
            stats["b_read"] += size
        elif op in (0x4f002400,0x4f000400,0x4f005400):
            require(8<=r<=15,"lane width")
            if op==0x4f005400:
                v[d] = bytes((a<<(r-8))&255 for a in v[x])
            else:
                shift = 16-r
                add = 1<<(shift-1) if op==0x4f002400 else 0
                v[d] = bytes(((signed(a)+add)>>shift)&255 for a in v[x])
            stats["vshift"] += 1
        elif op==0x4e80a400:                       # SMMLA
            sums = list(words(v[d]))
            for lane in range(4):
                sums[lane] += sum(signed(v[x][lane//2*8+j])*signed(v[r][lane%2*8+j])
                                  for j in range(8))
            v[d] = lanes(sums)
            stats["mac"] += 1
        elif op==0x6ea09400:                       # MLS
            v[d] = lanes(a-b*c for a,b,c in zip(words(v[d]),words(v[x]),words(v[r])))
            stats["vmls"] += 1
        elif op in (0x4c804c00,0x4c800c00):
            count = 3 if op==0x4c804c00 else 4
            require(x==0 and r==31 and count*2==n,"row store")
            for j in (0,8):
                for z in v[d:d+count]:
                    out.extend(z[j:j+8])
        elif op==0x4ec03800:
            v[d] = v[x][:8]+v[r][:8]
        elif ins==0x3c810404:
            out.extend(v[4])
        elif ins==0xfd000002:
            out.extend(v[2][:8])
        elif ins==0xad001404:
            out.extend(v[4]+v[5])
        else:
            raise ValueError(f"position {pc}, word {ins:#x}")
        pc = step
    require(out==want and g[1]==len(left) and g[5]==len(right),"answers or final pointers")
    stats["write"] = len(out)
    expected = price(m,k,n)
    for field in ("scan","write","vshift","vmls","a_load","b_load","mac","a_read","b_read"):
        require(stats[field]==expected[field],f"{m}x{k}x{n} {field} {stats[field]} vs {expected[field]}")
    return seen


def check_assembly():
    trit_span.audit_asm()
    for symbol,code in assembly().items():
        seen = set()
        n = int(symbol[-1])
        for m in (1,2,7,8,9,15,16,17,23,24,31,32,33,79,80,81):
            seen |= trace(code,m,128*(1+m%3),n)
        require(seen=={i for i,x in enumerate(code) if x},"uncovered instruction")
        print(symbol,len(seen),"static positions covered")


def main():
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--asm",action="store_true")
    args = cli.parse_args()
    trit_span.verify()
    check_digest()
    if args.asm:
        check_assembly()
    names = "total right scan left table a_read b_read write mac".split()
    print("m k n",*names)
    for (m,k),n in product(((9,128),(10,128),(16,128),(79,128),(80,128),(81,128),
                            (509,128),(80,1024),(80,65408)),(4,6,8)):
        v = price(m,k,n)
        print(m,k,n,*(v[f] for f in names))


if __name__=="__main__":
    main()
