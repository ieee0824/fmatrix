"""Byte-independent ARMv6 projection tests on a temporary emulated Zero."""
from pathlib import Path
from tempfile import TemporaryDirectory
import struct


def words(*x):
    return struct.pack("<"+"I"*len(x),*x)


def floats(xs):
    return struct.pack("<"+"f"*len(xs),*xs)


def fixture(mode,k=32,zero=False):
    m=16
    group=32 if mode in (101,102) else k
    block=mode in (96,97) or mode>=99
    four=98<=mode<=101 or mode in (104,106,109,119)
    lim=7 if four else 127
    w=[[((i*19+11*j+3*i*j)%(2*lim+1)-lim) for j in range(k)] for i in range(m)]
    x=[0.0]*k if zero else [127.0,-125.,.5,1.5,-2.5,-3.5,4.5,-5.5]+[float((j*31)%249-124) for j in range(k-8)]
    if (103<=mode<=107 or mode==119) and not zero:
        x[0],x[1]=32767.0,-32765.0
    raw=bytearray()
    expected=[]
    if mode<94:
        lanes=16 if mode==92 else 8
        for a in range(0,m,lanes):
            for j in range(k):
                raw+=floats([w[i][j] for i in range(a,a+lanes)])
        expected=[sum(a*b for a,b in zip(row,x)) for row in w]
    else:
        data=bytearray()
        for row in w:
            if four:
                data.extend((a+8)|((b+8)<<4) for a,b in zip(row[::2],row[1::2]))
            else:
                data.extend(a&255 for a in row)
        step=k//2 if four else k
        if block:
            for a in range(0,m,2):
                for j in range(a*step,(a+1)*step,4):
                    raw+=data[j:j+4]+data[j+step:j+step+4]
        else:
            raw=data
        scales=[2.0**(-(1+i%5)) for i in range(m*k//group)]
        raw+=floats(scales)
        for i,row in enumerate(w):
            s=0.0
            for pos in range(0,k,group):
                dot=sum(row[j]*round(x[j]) for j in range(pos,pos+group))
                s+=dot*scales[(i*k+pos)//group]
            expected.append(s)
    return words(mode,m,k,1,3,0)+raw+floats(x), expected


def verify_projection(call,p,version):
    count=0
    for mode in list(range(90,110 if version>=39 else 105 if version>=38 else 103))+([119] if version>=43 else []):
        for k in (16,32,96,320):
            if mode in (101,102) and k%32:
                continue
            request,expected=fixture(mode,k)
            reply=call(p,2,request)
            assert struct.unpack_from("<I",reply,12)[0]==version
            assert struct.unpack_from("<I",reply,4)[0]==3
            got=struct.unpack("<16f",reply[16:])
            assert list(got)==expected,(mode,k,got,expected)
            count+=1
        request,_=fixture(mode,zero=True)
        assert call(p,2,request)[16:]==bytes(64)
        for bad in (request[:-1],request+b"x",request[:12]+words(2)+request[16:],
                    request[:8]+words(15)+request[12:]):
            call(p,2,bad,4)
    if version >= 38:
        for mode in range(103,110 if version>=39 else 105):
            request,_=fixture(mode,528)
            call(p,2,request,4)
    for mode in (83,89,0xffffffff):
        call(p,2,words(mode,1,1,1,1,0,0,0),4)
    # The vector length must be scalar again after the short-vector kernel.
    request=words(0,1,2,1,1,0)+floats([2.,3.,4.,5.])
    assert call(p,2,request)[16:]==floats([23.])
    print(f"PASS {count} projections in {21 if version>=43 else 20 if version>=39 else 15 if version>=38 else 13} modes, tie rounding, zeros, malformed frames, FPSCR",flush=True)


if __name__=="__main__":
    import emulate
    def run(p):
        version=emulate.unpack(emulate.call(p,2,words(0,1,1,1,1,0,0,0)))[3]
        assert version>=32
        verify_projection(emulate.call,p,version)
    emulate.testapp=run
    with TemporaryDirectory() as d:
        image=Path(d)/"test.img"
        emulate.makecard(image)
        emulate.boot(image,1,False)
