"""Independent reduction slabs and paired slot state on an emulated Zero."""
from pathlib import Path
from tempfile import TemporaryDirectory
import struct
from batch_test import words, floats


def verify_slabs(call,p,version):
    count = 0
    depths = [64,64,64,80,80,80,96,96,96,128,128,160,48,32,64,80,96,96,64,80,96,96]
    for mode,depth in enumerate(depths,150):
        m,n,k = 4,8,depth+4
        a = [[((i*3+j*7+j*i)%15-7) for j in range(k)] for i in range(m)]
        b = [[((j*5+r*13+j*r)%13-6) for j in range(n)] for r in range(k)]
        x,y=[],[]
        for l in range(0,k,depth):
            cols = range(l,min(l+depth,k))
            x += [a[i][h] for h in cols for i in range(m)]
            y += [b[h][j+q] for j in range(0,n,4) for h in cols for q in range(4)]
        if mode>=164:
            x=[v for row in a for v in row]
        if mode>=168:
            y=[v for row in b for v in row]
        want=floats([sum(a[i][h]*b[h][j] for h in range(k)) for i in range(m) for j in range(n)])
        payload=words(mode,m,k,n,2,0)+floats(x+y)
        r=call(p,2,payload)
        assert struct.unpack_from("<I",r,12)==(version,) and r[16:]==want,mode
        count+=1
        for bad in (payload[:-4],payload+b"abcd",words(mode,m,3,n,1,0)+bytes(3*(m+n)*4)):
            call(p,2,bad,4)
    for op in (149,172):
        call(p,2,words(op,4,4,4,1,0)+bytes(128),4)
    print(f"PASS {count} slab modes, short final depth, repeated accumulation and rejection",flush=True)

    def put(slot,v):
        assert call(p,2,words(16,slot,0)+v)==words(len(v))
    def read(slot,v,valid):
        result=call(p,2,words(17,slot,len(v),1,0),0 if valid else 4)
        if valid:
            assert result[16:]==floats([6.])
    frame=words(0,1,1,1,1,0)+floats([2.,3.])
    for n in range(4):
        i=2*n
        put(i+1,frame)
        put(i,frame)
        read(i+1,frame,True)
        put(8+n,frame)
        read(i+1,frame,False)
        read(i,frame,False)
        read(8+n,frame,True)
        call(p,2,words(16,i+1,4,0),4)
        put(i,frame)
        read(8+n,frame,False)
        read(i+1,frame,False)
        read(i,frame,True)
        put(8+n,frame)
        put(i+1,frame)
        read(8+n,frame,False)
        read(i+1,frame,True)
    for bad in (words(16,12,0),words(16,8,0xfffff8,0),words(16,9,0xffffffff),words(17,11,0,1,0)):
        call(p,2,bad,4)
    print("PASS four double slots and mutual invalidation across all eight single slots",flush=True)


if __name__=="__main__":
    import emulate
    def run(p):
        version=emulate.unpack(emulate.call(p,2,words(0,1,1,1,1,0,0,0)))[3]
        assert version>=35
        verify_slabs(emulate.call,p,version)
    emulate.testapp=run
    with TemporaryDirectory() as d:
        image=Path(d)/"test.img"
        emulate.makecard(image)
        emulate.boot(image,1,False)
