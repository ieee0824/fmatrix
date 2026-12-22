"""Independent small and full-range INT6 vectors for the bare-metal kernels."""
from pathlib import Path
import struct
from tempfile import TemporaryDirectory
from projection_test import words, floats


def packed(row, linear, literal=False):
    out=bytearray()
    for offset in range(0,len(row),16):
        u=[q+32 for q in row[offset:offset+16]]
        if linear:
            out.extend(sum(z<<(6*j) for j,z in enumerate(u)).to_bytes(12,"little"))
            continue
        halves=[]
        for i in (0,8):
            z=u[i:i+8]
            a=(z[0]<<4)+(z[1]<<10)
            b=(z[2]<<4)+(z[3]<<10)
            c=(z[4]<<4)+(z[5]<<10)+((z[6]>>4)^(z[0]&3))+4*((z[7]>>4)^(z[2]&3))
            if literal:
                c=c&~15 | z[6]>>4 | (z[7]>>4)<<2
            halves.append([a,b,c])
        for h in (0,1):
            if literal:
                halves[h][0]|=u[8*h+6]&15
                halves[h][1]|=u[8*h+7]&15
                continue
            c=halves[h][2]
            prev=halves[1-h][2]
            halves[h][0]|=(u[8*h+6]^(prev>>12))&15
            halves[h][1]|=(u[8*h+7]^(prev>>14)^(c<<2))&15
        out.extend(words(*(a+(b<<16) for a,b in zip(*halves))))
    return out


def f32(x):
    return struct.unpack("<f",struct.pack("<f",x))[0]


def interleaved(rows,literal):
    result=bytearray()
    for i in range(0,len(rows),2):
        for j in range(0,len(rows[0]),16):
            order=(0,1,4,5,3,7,2,6)
            lines=[struct.unpack("<3I",packed([row[j+h+k] for h in (0,8) for k in order],False,literal))
                   for row in rows[i:i+2]]
            for w in (0,2,1):
                result.extend(words(lines[0][w],lines[1][w]))
    return result


def verify_six(call,p,version):
    n=0
    for k in (16,32,48,96,320,512):
        weights=[[((i*j+13*j+i*7)%64)-32 for j in range(k)] for i in range(7)]
        weights[0]=[-32]*k
        weights[1]=[31]*k
        weights[2]=[0]*k
        m=len(weights)
        step=[-0.25,0.125,-0.5,2,4,8,-16]
        for x in ([32767]*k,[-32767]*k,[0]*k,[32767,-32767,.5,1.5,2.5,-2.5,-1.5,-.5]+
                  [(i*997)%65535-32767 for i in range(k-8)]):
            y=floats([0.0+f32(sum(q*round(v) for q,v in zip(row,x)))*s for row,s in zip(weights,step)])
            if version>=43:
                for op in (117,118):
                    good=words(op,m-1,k,1,2,0)+interleaved(weights[:-1],op==118)+floats(step[:-1])+floats(x)
                    reply=call(p,2,good)
                    assert reply[16:]==y[:-4],(op,k,struct.unpack("<6f",reply[16:]),struct.unpack("<6f",y[:-4]))
                    n+=1
                    if x[0]==0:
                        call(p,2,words(op,m,k,1,2,0)+bytes(m*(3*k//4+4))+floats(x),4)
            for op in range(111,117 if version>=43 else 116):
                req=words(op,m,k,1,2,0)+b"".join(packed(r,op==111,op==116) for r in weights)+floats(step)+floats(x)
                ans=call(p,2,req)
                assert struct.unpack_from("<I",ans,12)[0]==version
                assert ans[16:]==y,(op,k,struct.unpack("<7f",ans[16:]),struct.unpack("<7f",y))
                n+=1
                if k==16 and x[0]==0:
                    for bad in (req[:-1],req+bytes(4),req[:8]+words(15)+req[12:],req[:8]+words(528)+req[12:],
                                req[:-4]+words(0x7fc12345)):
                        call(p,2,bad,4)
    print(f"PASS {n} INT6 products, odd row counts, negative scales, full accumulator range, invalid requests",flush=True)


if __name__=="__main__":
    import emulate
    def run(p):
        version=emulate.unpack(emulate.call(p,2,words(0,1,1,1,1,0,0,0)))[3]
        assert version>=41
        verify_six(emulate.call,p,version)
    emulate.testapp=run
    with TemporaryDirectory() as d:
        image=Path(d)/"test.img"
        emulate.makecard(image)
        emulate.boot(image,1,False)
