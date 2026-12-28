"""Reuse signed A, B, answers and nine controls. New two-bit readers take no hints."""
from argparse import ArgumentParser
from struct import iter_unpack

from armprobe.report import require
from row_book_plan import FIXTURES, ROOT as BOOK, digest, read, output
from trit_book_review import cost
from trit_pilot import Case, summary

ROOT = BOOK.parent/"gray"
SOURCES = (BOOK,BOOK.parent/"hold")
NAMES = tuple("dense csr raw ref2 ref4 mix2 mix4 tile2 tile4 mask2 mask4 skip2 skip4 walk2 walk4 walk20 delta2 delta4 tri2 tri4".split())
CONTROLS = NAMES[:9]
ADDED = NAMES[9:]
SMOKE = ("book-corpus-uci-tic","book-corpus-mnist-6","book-uniform-509","hold-width43-1021")
WALKS = dict(walk2=(3,256),walk4=(6,512),walk20=(32,0))


def case(r):
    name,m = r["case"],int(r["m"])
    f = (FIXTURES/(name+".pmm1")).read_bytes()
    require(digest(f)==r["frame"] and len(f)==int(r["frame_B"]),"frame "+name)
    x = 64+128*m
    rows = tuple(iter_unpack("<128b",f[64:x]))
    right = tuple(iter_unpack("<4b",f[x:x+512]))
    answers = tuple(iter_unpack("<4i",f[x+512:x+512+16*m]))
    c = Case(name,r["band"],m,128,rows,right,answers)
    require(all(str(v)==r[k] for k,v in summary(c).items()),"operands "+name)
    return c


def records(c):
    from trit_block_sparse import masks, evaluate
    from trit_block_basis import full4
    from trit_block_codec import encode, verify, LAYOUTS, price
    from trit_walk_words import scan_cost
    m = c.m
    raw = b"".join(map(masks,c.rows))
    for tag,right,scan,passes,size in (("mask2",1348,25+306*m,2,2048),("mask4",1342,7+298*m,1,4096)):
        yield tag,dict(left=32*m,table=size,terms=64*m,total=right+scan,passes=passes),0,raw
    yield from evaluate(c)
    for tag,(g,k) in WALKS.items():
        data = full4(c,k)
        yield tag,dict(left=32*m,table=648*g,terms=32*m,total=217*32+scan_cost(m,g),passes=(31+g)//g),0,data
    for tag in ("delta2","delta4","tri2","tri4"):
        layout = LAYOUTS[tag]
        data = encode(layout,c.rows)
        verify(c,layout,data)
        yield tag,price(tag,m),0,data


def material(r,old):
    c = case(r)
    for key in CONTROLS:
        p = old[c.name,key]
        yield dict(case=c.name,method=key,left_B=p["left_B"],work_B=p["work_B"],
                   terms=p["terms"],sparse=0,passes=1,kernel=cost(r,p)["total"],left_sha=p["left_sha"])
    for key,p,n,data in records(c):
        require(0<len(data)==p["left"]<=32*c.m and len(data)%2==0,"retained span "+key)
        yield dict(case=c.name,method=key,left_B=p["left"],work_B=p["table"],terms=p["terms"],
                   sparse=n,passes=p["passes"],kernel=p["total"],left_sha=digest(data))


def source():
    for folder in SOURCES:
        old = {(p["case"],p["method"]):p for p in read(folder/"plans.csv")}
        for r in read(folder/"cases.csv"):
            yield r,old


def main(check,smoke):
    panels,plans = [],[]
    for r,old in source():
        if smoke and r["case"] not in SMOKE:
            continue
        rows = list(material(r,old))
        require(tuple(x["method"] for x in rows)==NAMES,"reader order")
        panels.append(r)
        plans.extend(rows)
        print(r["case"],sum(int(z["left_B"]) for z in rows[9:]),flush=True)
    require(len(panels)==(len(SMOKE) if smoke else 56),"panel count")
    if not smoke:
        output(ROOT/"cases.csv",panels,check)
        output(ROOT/"plans.csv",plans,check)


if __name__=="__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--check",action="store_true")
    cli.add_argument("--smoke",action="store_true")
    main(**vars(cli.parse_args()))
