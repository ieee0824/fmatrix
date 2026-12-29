"""Independent encodings for short passes on full-support ternary panels."""
from argparse import ArgumentParser
from struct import pack
from functools import lru_cache

from trit_bipolar import ROOT as BEFORE, KINDS, signs, make, summary
from row_narrow_plan import FIXTURES, digest, read, output, require
from trit_signs import price, encode, PATHS, ROW

ROOT = BEFORE.parent/"signbands"
NAMES = tuple("signs42 signs44 signs672 signs674 rows2 planes2 rows4 planes4 r256s p256s r128 p128 r256 p256 r384 p384 r512 p512 r768 p768".split())
SIZES = (65,127,255,256,257,320,384,448,512,641,768,1024,2048,4096)
WIDTHS = (128,256,384,512,768)


def params(name):
    require(name in NAMES,"format")
    if name.startswith("signs"):
        return NAMES.index(name),4096,False
    short = name.endswith("s")
    mode = 2 if short or name in ("rows2","planes2") else 3
    height = 4096 if name in ("rows2","planes2","rows4","planes4") else int(name[1:].rstrip("s"))
    require(height in (*WIDTHS,4096),"height")
    return mode,height,name.startswith("p")


def panel(kind,m):
    i=KINDS.index(kind)
    seed=2026122900+3*m+i
    return make(f"signbands-{kind}-{m}",kind,signs(kind,m,seed),seed+100000)


def wire(c):
    a=bytes(x&255 for row in c.rows for x in row)
    b=bytes(x&255 for row in c.b for x in row)
    answer=b"".join(pack("<4i",*row) for row in c.expected)
    size=576+128*c.m+((16*c.m+31)&~31)
    h=pack("<16I",0x314d4d50,size,1,0,0,0,0,0,size-32,c.m,128,4,0,0,0,0)
    data=h+a+b+answer+bytes((-len(answer))%32)
    require(len(data)==size and set(a)=={1,255},"frame")
    r=summary(c)
    return data,dict(r,degree=0,nnz=128*c.m,aux_B=0,frame_B=len(data),frame=digest(data))


def transpose(body,g):
    start=0
    m=len(body)//20
    require(20*m==len(body) and sum(g)==20,"planes")
    data=bytearray()
    for width in g:
        for i in range(m):
            off=20*i+start
            data.extend(body[off:off+width])
        start+=width
    return bytes(data)


def metadata(name,m):
    mode,h,planes=params(name)
    count=(m+h-1)//h
    p=price(m,mode)
    return dict(method=name,mode=mode,height=h,planes=int(planes),blocks=count,
                left_B=p["left"],work_B=p["table"],kernel=p["total"]+(count-1)*(p["total"]-m*ROW[mode]),
                read=p["read"],write=p["write"],table_read=p["table_read"],table_write=p["table_write"]*count)


def plans(c):
    @lru_cache(None)
    def segments(mode,h):
        return [encode(c.rows[i:i+h],mode) for i in range(0,c.m,h)]
    for name in NAMES:
        mode,h,planes=params(name)
        blocks=segments(mode,min(c.m,h))
        if planes:
            blocks=[transpose(x,[g for w,g in PATHS[mode]]) for x in blocks]
        body=b"".join(blocks)
        p=metadata(name,c.m)
        require(len(body)==p["left_B"] and len(blocks)==p["blocks"],"sizes")
        yield dict(case=c.name,**p,left_sha=digest(body))
    segments.cache_clear()


def main(check,frames):
    cases,records=[],[]
    for m in SIZES:
        for kind in KINDS:
            c=panel(kind,m)
            data,r=wire(c)
            if frames:
                f=FIXTURES/(c.name+".pmm1")
                f.parent.mkdir(parents=True,exist_ok=True)
                if not f.exists():
                    with f.open("xb") as out:
                        out.write(data)
                require(digest(f.read_bytes())==r["frame"],"changed frame")
            cases.append(r)
            records.extend(plans(c))
        print(m,len(records),flush=True)
    require(len(cases)==42 and len(records)==840,"coverage")
    output(ROOT/"cases.csv",cases,check)
    output(ROOT/"plans.csv",records,check)


if __name__=="__main__":
    cli=ArgumentParser(description=__doc__)
    cli.add_argument("--check",action="store_true")
    cli.add_argument("--frames",action="store_true")
    main(**vars(cli.parse_args()))
