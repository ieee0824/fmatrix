"""Prepare the signed table programs. Only instructions and reusable hints enter the frame."""
from argparse import ArgumentParser
from struct import pack, pack_into, unpack_from

from armprobe.report import require
from row_compact import read
from row_match import FIXTURES
from row_order import output
from row_trit_plan import ROOT as TRIT, digest
from trit_pilot import cases, summary

ROOT = TRIT.parent/"book"
CONTROLS = ("dense","csr","raw","split","half","ref2","ref4","mix2","mix4")
BASE = ("plain2","plain4","pdual2","pdual4","lut2","lut4","lut4dual")
TILES = ("tile2","tile4","tdual2","tdual4")
ORIGINAL = dict(zip(TILES,BASE,strict=False))
NAMES = CONTROLS+BASE+TILES
HEADER = 16*len(NAMES)


def stored(folder,keys):
    rows = read(folder/"cases.csv")
    plans = iter(read(folder/"plans.csv"))
    n = 16 if folder==TRIT else 20
    result = {}
    for row in rows:
        key = row["case"]
        raw = (FIXTURES/(key+".pmm1")).read_bytes()
        require(digest(raw)==row["frame"],"control frame")
        m = int(row["m"])
        start = 576+128*m+((16*m+31)&~31)
        off = start+4*n
        for _ in range(n):
            p = next(plans)
            require(p["case"]==key,"plan order")
            size = int(p["plan_B"])
            h = raw[off:off+size]
            off += size
            require(digest(h)==p["plan_sha"],"control plan")
            if p["method"] in keys:
                result[row["inputs"],p["method"]] = p,h
        require(off==start+int(row["aux_B"]),"control end")
    require(len(result)==26*len(keys) and next(plans,None) is None,"base roster")
    return result


def book(c,controls,*,family="book"):
    from trit_book_basis import plans as basis
    from trit_book_lut import plans as lut
    new = {**basis(c),**lut(c)}
    require(set(new)==set(BASE),"column methods")
    info = summary(c)
    name = family+"-"+c.name.split("-",1)[1]
    m = c.m
    meta = bytearray(HEADER)
    rows = []
    for idx,n in enumerate(NAMES):
        if n in CONTROLS:
            p,h = controls[info["inputs"],n]
            size,w = int(p["left_B"]),int(p["work_B"])
            r = {k:int(p[k]) for k in ("groups","terms","refs","reverse","zero")}
            sha = p["left_sha"]
            d,slots,dual,prog = 0,0,False,b""
        else:
            dual,slots,prog,h,body = new[ORIGINAL.get(n,n)]
            d = len(prog)//4
            require(d<=4096 and len(prog)==4*d and len(h)<=65536,"aux capacity")
            size,w = len(body)+len(prog),8*slots*(1+int(dual))
            rowsz = (2-int(dual))*m
            t = (len(body)-rowsz)//2
            require(len(body)==rowsz+2*t and 0<=t<=128*m and
                    128<=slots and w<=(2048 if n.endswith("2") else 4096),"body capacity")
            r = dict(groups=m,terms=t,refs=0,reverse=0,zero=sum(not any(x) for x in c.rows))
            sha = digest(prog+body)
        off = len(meta)
        pack_into("<IHHII",meta,16*idx,size,slots,d,off,len(h))
        meta.extend(prog)
        meta.extend(h)
        rows.append(dict(case=name,method=n,**r,left_B=size,work_B=w,dual=int(dual),slots=slots,
                         updates=d,offset=off,hints_B=len(h),program_sha=digest(prog),hint_sha=digest(h),
                         left_sha=sha))
    require(HEADER<=len(meta)<=1<<20,"aux")
    a = bytes(x&255 for row in c.rows for x in row)
    b = bytes(x&255 for row in c.b for x in row)
    y = b"".join(pack("<4i",*row) for row in c.expected)
    raw = bytearray(bytes(64)+a+b+y+bytes(-len(y)%32)+meta+bytes(-len(meta)%32))
    pack_into("<3I",raw,0,0x314d4d50,len(raw),1)
    pack_into("<5I",raw,32,len(raw)-32,m,128,4,len(meta))
    return raw,dict(info,case=name,degree=0,nnz=info["positive"]+info["negative"],
                    aux_B=len(meta),frame_B=len(raw),frame=digest(raw),
                    fours=sum(sum(x!=0 for x in row)//4 for row in c.rows)),rows


def main(args):
    controls = {**stored(TRIT,CONTROLS[:7]),**stored(TRIT.parent/"splice",CONTROLS[7:])}
    panels,plans = [],[]
    for c in cases():
        raw,r,rows = book(c,controls)
        if args.frames:
            path = FIXTURES/(r["case"]+".pmm1")
            if not path.exists():
                with path.open("xb") as f:
                    f.write(raw)
            require(path.read_bytes()==raw,"changed book frame "+r["case"])
        panels.append(r)
        plans.extend(rows)
        print(r["case"],r["aux_B"],r["frame_B"],flush=True)
    require(len(panels)==26 and len(plans)==520,"roster")
    output(ROOT/"cases.csv",panels,args.check)
    output(ROOT/"plans.csv",plans,args.check)


if __name__=="__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--check",action="store_true")
    cli.add_argument("--frames",action="store_true")
    main(cli.parse_args())
