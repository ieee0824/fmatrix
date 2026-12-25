"""Run fixed eight-record prefixes and their matched absolute controls."""
import struct

if __package__:
    from . import frames
else:
    import frames

o = frames.o
NAMES = ("index-12","frame-8","split-12","base-8")
INFO = o.h.LEFT+("groups","work_B","arena_B","checksum","sections","octets","prefix","only")
PHASES,BASE = o.PHASES,o.BASE
POINTS = {
    "fit": (0,63,96,127,143,168,196,255),
    "d1": (0,64,96,127,143,168,196,255),
    "d3": (0,63,96,128,143,168,196,255),
    "d7": (0,63,96,127,143,168,196,256),
    "skip": (0,64,92,115,140,193,218,246,286),
    "two": tuple(32*j for j in range(16)),
    "wide": tuple(65*j for j in range(16)),
    "both": tuple(65*j for j in range(8))+tuple(640+30*j for j in range(8)),
    "cross": tuple(65*j for j in range(6))+tuple(510+28*j for j in range(8))+tuple(900+65*j for j in range(10)),
    "tail": tuple(65*j for j in range(7))+tuple(570+31*j for j in range(8))+tuple(1000+65*j for j in range(8)),
}
SUITES = frames.SUITES | {"baseedge":len(POINTS)*len(o.WIDTHS)}


def edges():
    for k in o.WIDTHS:
        for label,values in POINTS.items():
            yield f"baseedge-{k}-{label}",k,[4095-values[-1]+p for p in values]


def series(suite):
    if suite!="baseedge":
        return frames.series(suite)
    data,meta = bytearray(32),[]
    m,n = 4,4
    for name,k,slots in edges():
        a = [0]*(m*k)
        b = [(33*i+81)%256-128 for i in range(k*n)]
        for start in range(0,m*k,8192):
            for j in slots:
                pos = start+(j//2)*4+(j&1)
                a[pos],a[pos+2] = -128,127
        frame,x,y = o.h.pc.frame(o.h.pc.Problem(name,m,k,n,a,b))
        data.extend(frame)
        meta.append(dict(suite=suite,case=name,m=m,k=k,n=n,nnz=2*len(slots)*m*(k//8192),inputs=x,answer=y))
    struct.pack_into("<4I",data,0,o.h.pc.MAGIC,len(data),len(meta),2048)
    return data,meta


if __name__=="__main__":
    o.main(SUITES,series,names=NAMES,info=INFO,flag=2048)
