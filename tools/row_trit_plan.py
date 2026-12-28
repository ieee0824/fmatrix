"""Generate left-only routing hints and bound the bytes consumed by each ternary reader."""
from argparse import ArgumentParser
from hashlib import sha256
from struct import pack,pack_into

from armprobe.report import require
from row_compact import read
from row_match import FIXTURES
from row_order import output
from trit_pilot import ROOT,cases,summary
from trit_routes import decode,routes
import trit_sparse as sparse

NAMES = ("dense","csr","raw","split","half","wide","ref-zero","prev","ref2","ref4","straight","unique","step2","step4","path2","path4")
PARENTS = NAMES[7:10]
ROUTES = NAMES[10:]
WIDE = ("wide","ref4","step4","path4")


def digest(data):
    return sha256(data).hexdigest()


def pair_plan(c,method,near):
    uses = [sparse.choose(c.rows,i,method,near) for i in range(c.m)]
    distances = [0 if p<0 else i-p for i,(p,_) in enumerate(uses)]
    lengths = [sum((x!=0 if method.wide else abs(x)) for x in d) for _,d in uses]
    require(all(0<=d<=min(i,256) and w<=(126 if d else 128)
                for i,(d,w) in enumerate(zip(distances,lengths))),"reference")
    return pack(f"<{c.m}H",*distances),sum(lengths),sum(d>0 for d in distances)


def split_wire(rows):
    offsets,headers = bytearray(),bytearray()
    for row in rows:
        for sign in (1,-1):
            ids = [j for j,v in enumerate(row) if v==sign]
            headers.append(128-len(ids))
            for j in ids:
                offsets.extend(pack("<H",j*8))
    return bytes(offsets+headers[::-1])


def material(c,names=NAMES):
    m = c.m
    nnz = sum(v!=0 for r in c.rows for v in r)
    zero = sum(not any(r) for r in c.rows)
    chosen = routes(c) if set(names).intersection(ROUTES) else {}
    long = sparse.nearest(c.rows,256) if set(names).intersection(("ref2","ref4")) else None
    short = sparse.nearest(c.rows,1) if "prev" in names else None
    for name in names:
        groups,refs,terms,reverse = m,0,nnz,0
        plan = data = b""
        work = 4096 if name in WIDE else 2048
        if name in ("dense","csr"):
            size,work = (128*m,1024) if name=="dense" else (4*(nnz+m),0)
        else:
            if name in ROUTES:
                data = chosen[name]
                plan = data[2:2+2*m]
                seq = decode(c,name,data)
                groups = len(seq)
                terms = sum(n for n,_,_ in seq)
                refs = sum(s!=0 for _,s,_ in seq)
                reverse = sum(s<0 for _,s,_ in seq)
            elif name in PARENTS:
                near = short if name=="prev" else long
                k = sparse.BY_NAME["wide-ref" if name=="ref4" else "half-ref"]
                plan,terms,refs = pair_plan(c,k,near)
                data = sparse.encode(c.rows,k,near)
            elif name=="split":
                work = 1024
                data = split_wire(c.rows)
            elif name=="raw":
                work = 0
                data = sparse.encode(c.rows,sparse.BY_NAME["raw"],None)
            else:
                data = sparse.encode(c.rows,sparse.Method("x","half",wide=name=="wide"),None)
            size = len(data)
        require(len(plan)==(2*m if name in PARENTS+ROUTES else 0),"hint shape")
        yield dict(case=c.name,method=name,groups=groups,terms=terms,refs=refs,reverse=reverse,
                   zero=zero,left_B=size,work_B=work,plan_B=len(plan),plan_sha=digest(plan),
                   left_sha=digest(data) if data else ""),plan


def frame(c,info,specs):
    m = c.m
    a = bytes(v&255 for row in c.rows for v in row)
    b = bytes(v&255 for row in c.b for v in row)
    y = b"".join(pack("<4i",*row) for row in c.expected)
    require(digest(a+b)==info["inputs"] and digest(y)==info["answer"],"source")
    count = len(specs)
    hint = pack(f"<{count}I",*(r["left_B"] for r,_ in specs))+b"".join(v for _,v in specs)
    require(len(hint)==4*count+sum(r["plan_B"] for r,_ in specs),"hints")
    buf = bytearray(bytes(64)+a+b+y+bytes(-len(y)%32)+hint+bytes(-len(hint)%32))
    pack_into("<3I",buf,0,0x314d4d50,len(buf),1)
    pack_into("<5I",buf,32,len(buf)-32,m,128,4,len(hint))
    require(len(buf)+20<=4<<20,"slot")
    return buf,dict(info,degree=0,nnz=int(info["positive"])+int(info["negative"]),
                    aux_B=len(hint),frame_B=len(buf),frame=digest(buf),
                    fours=sum(sum(x!=0 for x in row)//4 for row in c.rows))


def build(items,roster,root,check,materialize,assemble=material):
    out,plans = [],[]
    if materialize:
        FIXTURES.mkdir(parents=True,exist_ok=True)
    for c,r in zip(items,roster,strict=True):
        require(r=={k:str(v) for k,v in summary(c).items()},"frozen input")
        specs = list(assemble(c))
        buf,v = frame(c,r,specs)
        out.append(v)
        plans.extend(x for x,_ in specs)
        if materialize:
            path = FIXTURES/(c.name+".pmm1")
            if not path.exists():
                with path.open("xb") as f:
                    f.write(buf)
            require(path.read_bytes()==buf,"frame mismatch "+c.name)
        print(c.name,c.m,len(buf))
    require(sum(v["frame_B"] for v in out)<96<<20,"QEMU capacity")
    output(root/"cases.csv",out,check)
    output(root/"plans.csv",plans,check)


if __name__=="__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--check",action="store_true")
    cli.add_argument("--frames",action="store_true")
    args = cli.parse_args()
    build(cases(),read(ROOT/"pilot.csv"),ROOT,args.check,args.frames)
