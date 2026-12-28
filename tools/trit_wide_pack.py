"""Static A64 audit for the left five-product code and shared right octets."""
from itertools import product
from pathlib import Path
from struct import iter_unpack
from subprocess import check_output
import os
import re

import trit_carry_pack as six

ROOT = Path(__file__).resolve().parents[1]


def left_price(m,k,five=True):
    """Only complete groups passed to the handwritten packer."""
    assert 0<m and m%10==0 and 0<k<=65408 and k%128==0
    row = six.price(m,k)
    if five:
        row["total"] = 21+13*(m//10)+70*row["packets"]
    return row


def right_price(k,n):
    """One fresh right operand. The fixed shuffle is shared by widths 6 and 8."""
    assert k>0 and k%128==0 and n in (4,6,8)
    total = 4+34*(k//128) if n==4 else 6+{6:42,8:50}[n]*(k//64)
    return dict(total=total,read=n*k,write=n*k,work=n*k,constant=16*(n!=4))


def price(m,k,n,five=True):
    """One left preparation and one right preparation. Excludes both products."""
    a,b = left_price(m,k,five),right_price(k,n)
    return dict(pack=a["total"],right=b["total"],total=a["total"]+b["total"],
                left=a["left"],work=b["work"],read=a["read"]+b["read"],
                write=a["write"]+b["write"],constant=b["constant"])


def words():
    """Read actual little-endian instructions, discarding alignment after RET."""
    root = Path(check_output(["go","env","GOROOT"],text=True).strip())
    code = {}
    for src in ("internal/tritcarry/wide_prefix5_arm64.s","internal/tritright/pack_arm64.s"):
        out = check_output(["go","tool","asm","-S","-I",str(root/"pkg/include"),
                            "-o",os.devnull,src],cwd=ROOT,text=True,
                           env=dict(os.environ,GOOS="linux",GOARCH="arm64"))
        for line in out.splitlines():
            if " STEXT " in line:
                name = line.split()[0].split(".")[-1]
                code[name] = []
                continue
            match = re.match(r"\s*0x([0-9a-f]+) ((?:[0-9a-f]{2} ){16})",line)
            if match:
                assert len(code[name])*4==int(match[1],16)
                code[name].extend(x for x, in iter_unpack("<I",bytes.fromhex(match[2])))
    for seq in code.values():
        while seq and seq[-1]==0:
            seq.pop()
        assert seq and seq[-1]==0xd65f03c0
    return code


def order():
    # Test the literal used by the Go wrapper instead of assuming the shuffle.
    source = (ROOT/"internal/tritright/pack_arm64.go").read_text()
    body = re.search(r"var wideEvenOdd = \[16\]byte\{([^}]*)\}",source)[1]
    index = list(map(int,re.findall(r"\d+",body)))
    assert index==[2*i+j for j in (0,1) for i in range(8)]
    return index


def run(code,src,args,cost,index=None):
    """Small decoder for just the instructions of these five leaf functions."""
    data = bytearray(cost["write"])
    touched = bytearray(len(src))
    stored = bytearray(len(data))
    v,reg = {},{}
    pc = pos = delta = extra = 0
    valid = None

    def read(r,size):
        at = reg[r]
        assert 0<=at<=len(src)-size and not any(touched[at:at+size])
        touched[at:at+size] = bytes([1])*size
        reg[r] += size
        return src[at:at+size]

    def store(r,buf):
        at = reg[r]
        size = len(buf)
        assert 0<=at<=len(data)-size and not any(stored[at:at+size])
        data[at:at+size] = bytes(buf)
        stored[at:at+size] = bytes([1])*size
        reg[r] += size

    load_shapes = {0x0cdf0000:(4,1),0x4cdf4400:(3,2),0x4cdf0400:(4,2)}
    stores = {0x0c9f2000:(4,8),0x4c9f6000:(3,16),0x4c9f2000:(4,16)}
    while True:
        x = code[pc]
        pc += 1
        pos += 1
        assert pos<=cost["total"],"unexpected loop"
        d,a,b = x&31,(x>>5)&31,(x>>16)&31
        form = x&0xfffffc00
        if x==0xd65f03c0:
            break
        if x&0xffc003e0==0xf94003e0:  # LDR from the ABI argument area
            reg[d] = args[((x>>10)&4095)-1]
        elif x&0xfff8fc00==0x4f00e400:  # MOVI .16B
            v[d] = [((x>>11)&224)|((x>>5)&31)]*16
        elif x&0xffc0fc00==0xd340fc00:
            reg[d] = reg[a]>>((x>>16)&63)
        elif x&0xffe00000==0x8b000000:
            reg[d] = reg[a]+(reg[b]<<((x>>10)&63))
        elif x&0xffe0ffe0==0xaa0003e0:
            reg[d] = reg[b]
        elif form==0xf1000400:
            delta = reg[a]-1
            if d!=31:
                reg[d] = delta
        elif x&0xff00001f==0x54000001:  # B.NE, signed word delta from this PC
            offset = (x>>5)&0x7ffff
            if delta:
                pc += (offset^0x40000)-0x40000-1
        elif x&0xffff8000==0xacc10000:  # LDP qD,qT,[xA],#32
            buf = read(a,32)
            v[d],v[(x>>10)&31] = list(buf[:16]),list(buf[16:])
        elif form==0x4e20b800:
            v[d] = [abs(six.s8(y)) for y in v[a]]
        elif x&0xffe0fc00==0x6e206400:
            v[d] = list(map(max,v[a],v[b]))
        elif x&0xffe0fc00==0x4e209400:
            v[d] = [(z+y*t)&255 for z,y,t in zip(v[d],v[a],v[b],strict=True)]
        elif form==0x4c9f8c00:  # ST2 .2D
            store(a,[y for j in (0,8) for i in (d,d+1) for y in v[i][j:j+8]])
        elif form==0x6e30a800:
            v[d] = [max(v[a])]
        elif form==0x0e013c00:
            reg[d] = v[a][0]
        elif x&0xffffffe0==0x9a9f87e0:
            reg[d] = int(delta<=0)
        elif x&0xffffffe0==0x3900a3e0:
            valid = bool(reg[d])
        elif form==0x3dc00000:  # LDR qD,[xA] for the shuffle
            assert index is not None and reg[a]==-1
            v[d] = index
            extra += 16
        elif form in load_shapes:
            count,size = load_shapes[form]
            buf = read(a,8*count*size)
            for i in range(count):
                v[d+i] = [buf[(j*count+i)*size+u] for j in range(8) for u in range(size)]
        elif x&0xffe0fc00==0x4e000000:  # TBL .16B, single source register
            v[d] = [v[a][i] if i<16 else 0 for i in v[b]]
        elif form in stores:
            count,size = stores[form]
            store(a,[z for j in range(count) for z in v[d+j][:size]])
        else:
            raise AssertionError((pc-1,hex(x)))
    assert pos==cost["total"] and extra==cost.get("constant",0)
    assert all(touched) and sum(touched)==cost["read"] and all(stored)
    return data,valid


def left_test(code,last):
    # Different cyclic permutations include every five-trit state.
    for m,k in ((10,128),(20,256),(30,384),(10,1024)):
        a = bytearray((((i+13*(r%2)+71*(r//10))//3**((r%10)//2))%3-1)&255
                      for r in range(m) for i in range(k))
        cost = left_price(m,k)
        dst,ok = run(code,a,[0,0,m//10,k],cost)
        assert ok
        for i,value in enumerate(dst):
            block,j = divmod(i,2*k)
            q,t = divmod(j,16)
            col,r = 8*q+t%8,t//8
            want = sum(w*six.s8(a[(10*block+2*d+r)*k+col])
                       for d,w in enumerate((1,3,9,27,last)))
            assert six.s8(value)==want
        for x in (2,127,128,254):
            original,a[-1] = a[-1],x
            assert run(code,a,[0,0,m//10,k],cost)[1] is False
            a[-1] = original


def right_test(code):
    index = order()
    for k in (128,256,384,1024):
        for n in (4,6,8):
            cost = right_price(k,n)
            # Recover every index using its low and high bytes separately.
            for shift in (0,8):
                b = bytearray((t>>shift)&255 for t in range(k*n))
                args = [0,0,k//(128 if n==4 else 64),-1]
                dst,ok = run(code[f"wideRight{n}NEON"],b,args,cost,index)
                assert ok is None
                expected = bytes(b[(r+t)*n+c] for t in range(0,k,8)
                                 for c in range(n) for r in range(8))
                assert dst==expected


def main():
    code = words()
    near,wide = code["packShortNEON"],code["packPrefix5NEON"]
    assert len(near)==len(wide)==104
    assert [i for i,(x,y) in enumerate(zip(near,wide,strict=True)) if x!=y]==[7]
    for seq,last in ((near,84),(wide,87)):
        values = [sum(x*w for x,w in zip(t,(1,3,9,27,last),strict=True))
                  for t in product((-1,0,1),repeat=5)]
        assert len(set(values))==243 and min(values)==-last-40 and max(values)==last+40
        left_test(seq,last)
    right_test(code)
    print("A64 words",{name:len(v) for name,v in code.items()})
    print("k 10-row-five 10-row-six right-4 right-6 right-8")
    for k in (128,256,384,1024,65408):
        print(k,left_price(10,k)["total"],left_price(10,k,False)["total"],
              *(right_price(k,n)["total"] for n in (4,6,8)))


if __name__=="__main__":
    main()
