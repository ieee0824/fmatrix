"""Reconstruct the longest safe 255-slot prefix from saved initial and extended recipes."""
from argparse import ArgumentParser
from hashlib import sha256
from struct import pack, pack_into
import subprocess

from armprobe.report import require
from pairs512_review import prefix_program
from rival_review_iv import center
from row_compact import read
from row_match import FIXTURES
from row_order import output
from row_pairs512_plan import ROOT as PRIOR

ROOT = PRIOR.parent/"reclaim"


def programs():
    cases = read(PRIOR/"cases.csv")
    pairs = read(PRIOR/"extra.csv")
    digest = sha256()
    records = []
    for r,v in zip(cases,pairs,strict=True):
        c = r["case"]
        require(c==v["case"],"different cases")
        frame = (FIXTURES/(c+".pmm1")).read_bytes()
        d,_,rows,_ = center(frame,r)
        extra = bytes.fromhex(v["hex"])
        edges = [(x+1,y+1) for x,y in zip(extra[::2],extra[1::2],strict=True)]
        program,live = prefix_program(rows,edges)
        payload = bytes(k for instruction in program for k in instruction)
        used = set()
        for x,y,z in program:
            require(1<=x<y<=255 and 1<=z<=255 and not used.intersection((x,y,z)),"liveness")
            used.add(z)
        before = sum(map(len,rows))
        after = sum(w.bit_count() for w in live)
        require(d==int(v["base"]) and before==int(r["hint"]) and before>=after>=int(r["after"])
                and (not program or d==127) and len(program)<=len(edges)<=256,"bad prefix")
        digest.update(payload)
        records.append(dict(case="reclaim-"+r["source"],source=c,before=before,after=after,
                            count=len(program),hex=payload.hex()))
    require(digest.hexdigest()=="48a438a13582ee2b4e921214d84c09b38d61cdde7042673cef87175fe25b4861",
            "different slot assignment")
    require(len(records)==42 and sum(r["count"] for r in records)==1211
            and sum(r["before"]-r["after"] for r in records)==122075,"different total")
    return records


def patch(data,m,row,v):
    """Retain the extended frame except for count, hint, and slot numbers."""
    at = 64+128*m+512+((16*m+31)&~31)
    aux = bytearray(data[at:at+1088])
    code = bytes.fromhex(v["hex"])
    h = int(v["count"])
    require(len(aux)==1088 and not any(aux[522:544]) and not any(aux[816:]) and
            0<=h<=min(254,int(row["extra"])) and 3*h==len(code),"program room")
    require(v["source"]==row["case"] and v["case"]=="reclaim-"+row["source"]
            and int(v["before"])==int(row["hint"]) and
            int(row["after"])<=int(v["after"])<=int(v["before"])-11*h,"program identity")
    for j in range(h):
        require(bytes(x+1 for x in aux[10+2*j:12+2*j])==code[3*j:3*j+2],"not a prefix")
    pack_into("<HI",aux,522,h,int(v["after"]))
    aux[816:816+h] = code[2::3]
    return data[:at]+aux+data[at+1088:],sha256(aux).hexdigest()


def frames(records,check):
    tool = ROOT.parents[2]/"build/arborplan-reclaim"
    subprocess.run(["go","build","-o",tool,"./cmd/arborplan"],cwd=ROOT.parents[2],check=True)
    out = []
    for v,row in zip(records,read(PRIOR/"cases.csv"),strict=True):
        m = int(row["m"])
        data = (FIXTURES/(row["case"]+".pmm1")).read_bytes()
        result,book_sha = patch(data,m,row,v)
        at = 64+128*m+512+((16*m+31)&~31)
        n = int(row["extra"])
        prior = data[at:at+1088]
        host = subprocess.run([tool,"-reclaim"],input=pack("<II",m,128)+data[64:64+128*m],
                              stdout=subprocess.PIPE,check=True).stdout
        expected = (prior[:10]+prior[544:816]+prior[10:10+2*n]+
                    pack("<IH",int(v["after"]),int(v["count"]))+bytes.fromhex(v["hex"]))
        require(host==expected,"Go host differs from independent prefix oracle")
        path = FIXTURES/(v["case"]+".pmm1")
        if not path.exists():
            with path.open("xb") as f:
                f.write(result)
        require(path.read_bytes()==result,"different reclaim frame")
        out.append(dict(row,case=v["case"],recipe_sha=book_sha,frame=sha256(result).hexdigest(),
                        writes=v["count"],remainder=v["after"]))
    output(ROOT/"cases.csv",out,check)


def main(check,materialize):
    rows = programs()
    output(ROOT/"programs.csv",rows,check)
    if materialize:
        frames(rows,check)
    print(len(rows),"cases",sum(x["count"] for x in rows),"overwrites",
          sum(x["before"]-x["after"] for x in rows),"terms removed")


if __name__=="__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--check",action="store_true")
    cli.add_argument("--frames",action="store_true")
    args = cli.parse_args()
    main(args.check,args.frames)
