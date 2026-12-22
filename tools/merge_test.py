"""Check distinct blocked reductions including a case where order matters."""
from pathlib import Path
from tempfile import TemporaryDirectory
import struct
from batch_test import words,floats


def f(x):
    return struct.unpack("<f",struct.pack("<f",x))[0]


def verify_merge(call,p,version):
    for mode,d in enumerate((80,64,96,128,80,96,80,96),200):
        m,k,n=4,2*d+4,8
        a=[[f(((i+3*j)%13-7)*.0105) for j in range(k)] for i in range(m)]
        b=[[f(((u+7*j+2*u*j)%31-15)*.061) for j in range(n)] for u in range(k)]
        # The first scalar yields a large cancellation in the last slab.
        # Round each of the little products before either summation.
        a[0]=[1.0]+[2**-25]*(k-2)+[-1.0]
        for row in b: row[0]=1.0
        x,y=[],[]
        for l in range(0,k,d):
            idx=range(l,min(l+d,k))
            x.extend(a[i][u] for u in idx for i in range(m))
            y.extend(b[u][j+q] for j in range(0,n,4) for u in idx for q in range(4))
        if mode>=204:
            x=sum(a,[])
        if mode>=206:
            y=sum(b,[])
        expected=[]
        for row in a:
            for col in zip(*b):
                z=0.0
                for l in range(0,k,d):
                    partial=0.0
                    for i in range(l,min(l+d,k)):
                        partial=f(partial+f(row[i]*col[i]))
                    z=f(z+partial)
                expected.append(z)
        assert expected[0]!=0
        payload=words(mode,m,k,n,3,0)+floats(x+y)
        rep=call(p,2,payload)
        assert struct.unpack_from("<I",rep,12)[0]==version
        assert rep[16:]==floats(expected), mode
        call(p,2,payload[:-4],4)
        call(p,2,payload+b"1234",4)
    for mode in (199,208):
        call(p,2,words(mode,4,4,4,1,0)+bytes(128),4)
    print("PASS eight independent slab sums, FP32 order, short last interval and invalid sizes",flush=True)


if __name__=="__main__":
    import emulate
    def run(p):
        version=emulate.unpack(emulate.call(p,2,words(0,1,1,1,1,0,0,0)))[3]
        assert version>=38
        verify_merge(emulate.call,p,version)
    emulate.testapp=run
    with TemporaryDirectory() as d:
        image=Path(d)/"test.img"
        emulate.makecard(image)
        emulate.boot(image,1,False)
