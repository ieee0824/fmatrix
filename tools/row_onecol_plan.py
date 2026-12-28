"""Transpose four signed test vectors without changing any input value or answer."""
from argparse import ArgumentParser
from struct import pack

import trit_one as one
import trit_few as few
import trit_denseone as dense
from row_narrow_plan import ROOT as SOURCE, FIXTURES, case, digest, read, output, require

ROOT = SOURCE.parent/"onecol"
NAMES = tuple("dense raw one few fewopt pick sample padraw padfive batchraw batchfive".split())


def packet(c):
    m = c.m
    left = b"".join(pack("<128b", *r) for r in c.rows)
    b = b"".join(pack("<128b", *r) for r in zip(*c.b))
    vals = b"".join(pack(f"<{m}i", *r) for r in zip(*c.expected))
    for v, expect in zip(zip(*c.b), zip(*c.expected), strict=True):
        require(all(sum(x*y for x,y in zip(r,v)) == t
                    for r,t in zip(c.rows,expect,strict=True)), "signed reference")
    size = 576+128*m+((16*m+31)&~31)
    header = pack("<16I", 0x314d4d50,size,1,0,0,0,0,0, size-32,m,128,4,0,0,0,0)
    return left+b, vals, header+left+b+vals+bytes((-len(vals))%32)


def sample(rows, exact):
    m = len(rows)
    if m <= 8:
        return exact
    choices = [rows[(2*i+1)*m//16] for i in range(8)]
    counts = [sum(x!=0 for x in row) for row in choices]
    scores = []
    for row,n in zip(choices,counts):
        groups = sum(map(len,few.banks(row)[0]))
        scores.append(min(10+3*n if n<=30 else 1000,48+3*groups if groups<=28 else 1000,183))
    value = (8+870)*8 + m*sum(scores)
    if max(counts)<=30:
        value = min(value, 8*8+m*sum(10+3*n for n in counts))
    return "one" if 8*one.price(m,min(counts)==128)["total"]<=value else "fewopt"


def plans(c, old, nnz):
    m, key = c.m, c.name
    signs = nnz == 128*m
    records = {}
    def record(n, sha, v, which="", times=4):
        # The kernel excludes the Go adapter. Include every read/write
        # of the output and the staging space, including transposition.
        records[n] = dict(case="onecol-"+key,method=n,reader=which or n,
                          left_B=v["left"],work_B=v["table"],left_sha=sha,
                          kernel=times*v["total"],calls=times,read=0,write=16*m,
                          table_read=times*v["table_read"],table_write=times*v["table_write"])

    record("dense",digest(bytes(x&255 for x in dense.layout(c.rows))),dense.price(m))
    record("raw",old[key,"raw"]["left_sha"],dict(left=2*m+nnz,table=0,total=3+12*m+3*nnz,
          table_read=0,table_write=0))
    record("one",digest(one.encode(c.rows,signs)),one.price(m,signs))
    for n in ("few","fewopt"):
        data, info = few.encode(c.rows,n=="fewopt")
        record(n,digest(data),info)
    winner = min(("one","fewopt"),key=lambda k:(records[k]["kernel"],records[k]["left_B"]))
    for n,choice in (("pick",winner),("sample",sample(c.rows,winner))):
        records[n] = dict(records[choice],method=n)
    for n in NAMES[7:]:
        p = old[key,"five2" if n.endswith("five") else "raw"]
        calls = 1 if n.startswith("batch") else 4
        record(n,p["left_sha"],dict(left=int(p["left_B"]),table=int(p["work_B"])+512+16*m,
               total=int(p["kernel"]),table_read=int(p["table_read"])+int(p["read"])+
               (4*nnz if n.endswith("raw") else 512)+16*m//calls,
               table_write=int(p["table_write"])+int(p["write"])+512),p["method"],calls)
    require(tuple(records)==NAMES,"method roster")
    return records.values()


def main(check):
    old = {(r["case"],r["method"]):r for r in read(SOURCE/"plans.csv")}
    rows, books = [], []
    for r in read(SOURCE/"cases.csv"):
        c = case(r)
        inputs, answer, blob = packet(c)
        name = "onecol-"+c.name
        path = FIXTURES/(name+".pmm1")
        row = dict(case=name,source=c.name,band=c.band,m=c.m,k=128,degree=0,nnz=r["nnz"],
                   inputs=digest(inputs),answer=digest(answer),aux_B=0,frame_B=len(blob),frame=digest(blob))
        if check or path.exists():
            require(path.read_bytes()==blob,"packet "+name)
        else:
            path.write_bytes(blob)
        rows.append(row)
        books.extend(plans(c,old,int(r["nnz"])))
    require(len(rows)==56 and len(books)==len(rows)*len(NAMES),"panels")
    output(ROOT/"cases.csv",rows,check)
    output(ROOT/"plans.csv",books,check)


if __name__=="__main__":
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--check",action="store_true")
    main(parser.parse_args().check)
