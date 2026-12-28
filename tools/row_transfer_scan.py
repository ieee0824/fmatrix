"""Recover all non-staged selector streams from the original rows, independent of Go."""
from argparse import ArgumentParser
from hashlib import sha256
from struct import pack_into

from armprobe.report import require
from emit_fixed import assignment,members,read_case
from ribbon_ratio import steps
from row_compact import read
from row_match import FIXTURES
from row_order import output
from row_pairs512_arm import plan as pairs
from row_unfold_arm import segment,oracle
from transfer_data import ROOT

DIRECT = ("dense","index","word4")
LOCAL = ("sized","bridge","expand","bank","round8","round","pad7","pad")
EXTENDED = ("fast-half","fast-top")


def record(r,data):
    c = r["case"]
    m,n = int(r["m"]),int(r["extra"])
    at = 576+128*m+((16*m+31)&~31)
    raw = (FIXTURES/(c+".pmm1")).read_bytes()
    require(sha256(raw).hexdigest()==r["frame"],"frame")
    index = bytearray()
    words = bytearray(16*m)
    groups = 0
    for i in range(m):
        line = raw[64+128*i:64+128*(i+1)]
        ids = bytes(j for j,x in enumerate(line) if x)
        groups += len(ids)//4
        index.append(len(ids))
        index.extend(ids)
        for j in ids:
            words[i*16+j//8] |= 1<<(j&7)
    t = int(r["nnz"])
    for name,bits,terms,g,ops in (
            ("dense",raw[64:64+128*m],128*m,0,986+444*m),
            ("index",index,t,groups,146+14*m+18*groups+6*(t-4*groups)),
            ("word4",words,32*m,0,4695+218*m)):
        sha = sha256(bits).hexdigest()
        require(sha==data[c,name]["left_sha"],"fixed reader "+name)
        yield dict(case=c,method=name,pairs=0,terms=terms,groups=g,discount=0,opened=0,scan=ops,sha256=sha)
    # The old row planner sees only the original fixed-size header.
    frame = bytearray(raw[:at+1088])
    for off,num in ((4,len(frame)),(32,len(frame)-32),(48,1088)):
        pack_into("<I",frame,off,num)
    p = oracle.unpack_frame(bytes(frame),r)
    decoder = oracle.Decoder(p)
    for name in LOCAL:
        if name=="bridge":
            path = steps(p.rows,"greedy")
        elif name in ("sized","expand"):
            path = oracle.decide(p.rows,p.weights,"plain" if name=="sized" else name)
        else:
            path = segment(p,name)
        s,left = oracle.pack(p,name,path)
        decoder.check(left,s)
        v = data[c,name]
        require(v["left_sha"]==s["sha256"] and int(v["left_B"])==len(left),"left "+c+" "+name)
        yield dict(case=c,method=name,pairs=len(p.pairs),terms=s["terms"],groups=s["groups"],
                   discount=s["copies"],opened=s["opened"],scan=s["scan"],sha256=s["sha256"])
    base = raw[at+544]
    extra = dict(case=c,base=base,count=n,hex=raw[at+10:at+10+2*n].hex())
    item = read_case(r,extra,raw)
    masks,hits = assignment(item.masks,item.edges)
    expanded = [[] for _ in range(m)]
    for j,mask in enumerate((*masks,*hits)):
        for i in members(mask):
            expanded[i].append(j)
    extended = pairs(c,r,list(map(tuple,expanded)))
    for name,key in zip(EXTENDED,("half","batch"),strict=True):
        s,v = extended[key],data[c,name]
        require(v["left_sha"]==s["sha256"] and v["left_B"]==s["left_B"],"pair reader "+c+" "+name)
        yield dict(case=c,method=name,pairs=s["pairs"],terms=s["terms"],groups=s["groups"],
                   discount=int(s["zeros"])-int(s["empty_groups"]),opened=0,scan=s["scan"],sha256=s["sha256"])


def main(check):
    layouts = {(r["case"],r["method"]):r for r in read(ROOT/"layouts.csv")}
    rows = []
    for r in read(ROOT/"cases.csv"):
        rows.extend(record(r,layouts))
    require(len(rows)==299,"controls")
    output(ROOT/"scans.csv",rows,check)
    print(len(rows),"matching stream digests")


if __name__=="__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--check",action="store_true")
    main(cli.parse_args().check)
