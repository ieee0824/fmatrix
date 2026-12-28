"""Verify all five-trit codes and the NEON packer's byte-level operations."""
from itertools import product
from fractions import Fraction
from pathlib import Path
from subprocess import check_output
import os
import re


ROOT = Path(__file__).resolve().parents[1]


def price(m,k):
    """Count only the complete ten-row groups passed to packNEON."""
    assert m>0 and m%10==0 and 128<=k<=65408 and k%128==0
    packets = (m//10)*(k//32)
    total = 23+13*(m//10)+90*packets
    return dict(total=total,read=m*k,write=m*k//5,left=m*k//5,table=0,
                packets=packets,validation=40*packets+12)


def s8(x):
    return (x+128)%256-128


def nearest(x):
    # Use symmetric division on the magnitude. The denominator is odd.
    q = (abs(x)*256+121)//243
    return q if x<0 else -q


def verify_codes():
    keys,codes = set(),set()
    for a in product((-1,0,1),repeat=5):
        x = sum(t*3**(4-j) for j,t in enumerate(a))
        q = nearest(x)
        assert q==127-(256*(x+121)+6)//243
        assert q==(-4315*x+2048)//4096
        assert q==-x+(-1753*x+16384)//32768
        assert -127<=q<=127
        parts = [s8(q*3**j) for j in range(6)]
        assert tuple(parts[d+1]-3*parts[d] for d in range(5))==tuple(t*256 for t in a)
        keys.add(x)
        codes.add(q)
    assert keys==set(range(-121,122)) and len(codes)==243
    nearest_margin = [x for x in keys if abs((13*x+121)%243-121)==121]
    assert sorted(nearest_margin)==[-28,28]
    lower = {x:Fraction(-2*nearest(x)-1,2*x) for x in range(1,122)}
    upper = {x:Fraction(-2*nearest(x)+1,2*x) for x in range(1,122)}
    assert max(lower.values())==Fraction(217,206)
    assert min(upper.values())==Fraction(59,56)
    assert [x for x in lower if lower[x]==max(lower.values())]==[103]
    assert [x for x in upper if upper[x]==min(upper.values())]==[28,84]
    # Signed power-of-two approximation with a single rounded product.
    # x=1..121 imposes a lower and an upper bound on the coefficient.
    good = {}
    for shift in range(1,16):
        n = 1<<shift
        lo = max((n*(-nearest(x))-n//2)//x+1 for x in range(1,122))
        hi = min((n*(-nearest(x))+n//2-1)//x for x in range(1,122))
        if hi>=lo:
            good[shift] = (lo,hi)
    assert min(good)==12 and good[12]==(4315,4315)
    assert all(((abs(s8(x))&255)<=1)==(s8(x) in (-1,0,1)) for x in range(256))
    print(len(codes),"codes, minimum single signed scale",min(good),good[min(good)])


def listing():
    root = Path(check_output(["go","env","GOROOT"],text=True).strip())
    text = check_output(["go","tool","asm","-S","-I",str(root/"pkg/include"),"-o",os.devnull,
                         "internal/tritcarry/pack_arm64.s"],cwd=ROOT,text=True,
                        env=dict(os.environ,GOOS="linux",GOARCH="arm64"))
    code = []
    for line in text.splitlines():
        row = re.match(r"\s*0x([0-9a-f]+)\s+\d+\s+\(.+?\)\s+(\S+)\s*(.*)",line)
        if not row or row[2] in ("TEXT","FUNCDATA","PCDATA"):
            continue
        assert int(row[1],16)==len(code)*4
        code.append((row[2],tuple(row[3].split(", "))))
    return code


def emulate(code,a,m,k):
    """Follow the actual A64 listing. Check in-bounds and unique reads/writes."""
    cost = price(m,k)
    read = bytearray(len(a))
    dst = [None]*cost["left"]
    args = {"dst":0,"a":0,"groups":m//10,"k":k}
    reg,v = {},{}
    positions = pc = delta = 0
    result = None
    while True:
        op,x = code[pc]
        pc += 1
        positions += 1
        assert positions<=cost["total"]
        if op=="RET":
            break
        if op=="MOVD":
            src,d = x
            if src.startswith("$"):
                reg[d] = int(src[1:])
            elif "(FP)" in src:
                reg[d] = args[src.split("+")[0].split("(")[0]]
            else:
                reg[d] = reg[src]
        elif op=="LSR":
            amt,r,d = x
            reg[d] = reg[r]>>int(amt[1:])
        elif op=="ADD":
            l,r,d = x
            a0,_,shift = l.partition("<<")
            reg[d] = reg[r]+(reg[a0]<<int(shift or 0))
        elif op=="SUBS":
            amt,d = x
            reg[d] -= int(amt[1:])
            delta = reg[d]
        elif op=="BNE":
            if delta:
                pc = int(x[0])//4
        elif op=="VMOVI":
            v[x[1].split(".")[0]] = [int(x[0][1:])]*16
        elif op=="VDUP":
            assert x[1].endswith(".H8")
            v[x[1].split(".")[0]] = [reg[x[0]]]*8
        elif op=="FLDPQ.P":
            r = x[0].split("(")[1].rstrip(")")
            p = reg[r]
            reg[r] += 32
            assert 0<=p<=len(a)-32 and not any(read[p:p+32])
            read[p:p+32] = bytes([1])*32
            v["V"+x[1][2:]] = list(a[p:p+16])
            v["V"+x[2][1:-1]] = list(a[p+16:p+32])
        elif op=="VABS":
            v[x[1].split(".")[0]] = [abs(s8(y)) for y in v[x[0].split(".")[0]]]
        elif op=="VUMAX":
            l,r,d = (s.split(".")[0] for s in x)
            v[d] = list(map(max,v[l],v[r]))
        elif op=="VMLA":
            c,b,d = (s.split(".")[0] for s in x)
            v[d] = [(z+y*t)&255 for z,y,t in zip(v[d],v[b],v[c],strict=True)]
        elif op in ("VSSHLL","VSSHLL2"):
            amt,r,d = x
            half = 8 if op=="VSSHLL2" else 0
            v[d.split(".")[0]] = [s8(y)<<int(amt[1:]) for y in v[r.split(".")[0]][half:half+8]]
        elif op=="WORD":
            insn = int(x[0][1:])
            assert insn&0xffe0fc00==0x6e60b400  # SQRDMULH .8H
            d,l,r = ("V"+str((insn>>shift)&31) for shift in (0,5,16))
            vals = [(a*b+16384)//32768 for a,b in zip(v[l],v[r],strict=True)]
            assert all(-32768<=z<=32767 for z in vals)
            v[d] = vals
        elif op=="VUZP1":
            r,l,d = (s.split(".")[0] for s in x)
            v[d] = [z&255 for z in v[l]+v[r]]
        elif op=="VST2.P":
            l,r = re.findall(r"V\d+",x[0])
            pos = reg["R0"]
            assert x[1]=="32(R0)" and pos<=len(dst)-32
            assert dst[pos:pos+32]==[None]*32
            dst[pos:pos+32] = [s8(z) for j in (0,8) for h in (l,r) for z in v[h][j:j+8]]
            reg["R0"] += 32
        elif op=="VUMAXV":
            v[x[1]] = [max(v[x[0].split(".")[0]])]
        elif op=="VMOV":
            reg[x[1]] = v[x[0].split(".")[0]][0]
        elif op=="CMP":
            delta = reg[x[1]]-int(x[0][1:])
        elif op=="CSET":
            assert x[0]=="LS"
            reg[x[1]] = int(delta<=0)
        elif op=="MOVB":
            result = bool(reg[x[0]])
        else:
            raise AssertionError((op,x))
    assert positions==cost["total"] and sum(read)==cost["read"] and reg["R0"]==cost["write"]
    assert result==all(s8(x) in (-1,0,1) for x in a)
    if result:
        want = []
        for i in range(0,m,10):
            for j in range(0,k,8):
                for r in (0,1):
                    for h in range(8):
                        value = sum(3**(4-d)*s8(a[(i+r+2*d)*k+j+h]) for d in range(5))
                        want.append(nearest(value))
        assert dst==want


def main():
    verify_codes()
    code = listing()
    for m,k in ((10,128),(20,256),(30,384),(10,1024)):
        a = bytearray((((i+19*(r%2)+53*(r//10))//3**(4-(r%10)//2))%3-1)&255
                      for r in range(m) for i in range(k))
        emulate(code,a,m,k)
        for value in (2,127,128,254):
            old = a[-1]
            a[-1] = value
            emulate(code,a,m,k)
            a[-1] = old
        print(m,k,price(m,k))
    print("packNEON",len(code),"instruction positions in code")


if __name__=="__main__":
    main()
