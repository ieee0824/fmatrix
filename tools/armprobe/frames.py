"""Run aligned, byte-offset four-record frames on the ARMv6 guest."""
import struct

if __package__:
    from . import octets as o
else:
    import octets as o

NAMES = ("words-8","index-12","frame-4","frame-8")
COUNTS = (4,5,8,9,57,60,61,62,64,65)
SPANS = (255,256)
SUITES = o.SUITES | {"frameedge":len(o.WIDTHS)*len(COUNTS)*len(SPANS)}
INFO = o.h.LEFT+("groups","work_B","arena_B","checksum","sections","quartets","active","doubles")
PHASES,BASE = o.PHASES,o.BASE


def edges():
    for k in o.WIDTHS:
        for n in COUNTS:
            for span in SPANS:
                slots = [4095-span+j*span//(n-1) for j in range(n)]
                yield f"frameedge-{k}-{n}-{span}",k,slots


def series(suite):
    if suite!="frameedge":
        return o.series(suite)
    data,meta = bytearray(32),[]
    m,n = 4,4
    for name,k,slots in edges():
        a = [0]*(m*k)
        b = [((33*i+65)%256)-128 for i in range(k*n)]
        for start in range(0,m*k,8192):
            for j in slots:
                ix = start+(j//2)*4+(j&1)
                a[ix],a[ix+2] = -128,127
        frame,x,y = o.h.pc.frame(o.h.pc.Problem(name,m,k,n,a,b))
        data.extend(frame)
        meta.append(dict(suite=suite,case=name,m=m,k=k,n=n,nnz=2*len(slots)*m*(k//8192),inputs=x,answer=y))
    struct.pack_into("<4I",data,0,o.h.pc.MAGIC,len(data),len(meta),1024)
    return data,meta


if __name__=="__main__":
    o.main(SUITES,series,names=NAMES,info=INFO,flag=1024)
