"""Independent ARM1176 full-depth layout, output and malformed frame checks."""
from pathlib import Path
from tempfile import TemporaryDirectory
import struct


def words(*x):
    return struct.pack("<"+"I"*len(x),*x)


def floats(xs):
    return struct.pack("<"+"f"*len(xs),*xs)


def verify_batch(call, p, version):
    count = 0
    for mode in range(120,148):
        wide = 130 <= mode <= 135
        plain = 130 <= mode <= 139
        stride = 8 if wide else 4
        for m, k, n in ((2 if wide else 4, 4, stride), (6 if wide else 8, 12, 40 if wide else 36),
                        (4, 96, 8)):
            a = [[((i+17*j+3*i*j)%23)-11 for j in range(k)] for i in range(m)]
            b = [[((3*r+5*j+7*r*j)%19)-9 for j in range(n)] for r in range(k)]
            x = [z for row in a for z in row] if plain else [
                a[i+q][j] for i in range(0,m,4) for j in range(k) for q in range(4)]
            y = [b[l][j+q] for j in range(0,n,stride) for l in range(k) for q in range(stride)]
            expected = [sum(a[i][l]*b[l][j] for l in range(k)) for i in range(m) for j in range(n)]
            request = words(mode,m,k,n,2,0)+floats(x+y)
            reply = call(p,2,request)
            assert struct.unpack_from("<3I",reply,4)[::2] == (2,version)
            assert reply[16:] == floats(expected), (mode,m,k,n)
            count += 1
        for bad in (request[:-4], request+b"bad!", words(mode,3,4,8,1,0)+bytes(4*4*11),
                    words(mode,4,3,8,1,0)+bytes(4*3*12),words(mode,4,4,7,1,0)+bytes(4*4*11)):
            call(p,2,bad,4)
        if wide:
            call(p,2,words(mode,4,4,4,1,0)+bytes(4*4*8),4)
    for mode in (108,109,111,119,148,0xffffffff):
        call(p,2,words(mode,4,4,4,1,0)+bytes(4*4*8),4)
    req = words(0,1,2,1,1,0)+floats([2.,3.,4.,5.])
    assert call(p,2,req)[16:] == floats([23.])
    print(f"PASS {count} full-depth products, 28 modes, partial strips, malformed frames, FPSCR",flush=True)


if __name__=="__main__":
    import emulate
    def run(p):
        version=emulate.unpack(emulate.call(p,2,words(0,1,1,1,1,0,0,0)))[3]
        assert version>=34
        verify_batch(emulate.call,p,version)
    emulate.testapp=run
    with TemporaryDirectory() as d:
        image=Path(d)/"test.img"
        emulate.makecard(image)
        emulate.boot(image,1,False)
