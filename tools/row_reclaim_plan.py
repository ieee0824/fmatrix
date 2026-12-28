"""Reconstruct the longest safe 255-slot prefix from saved initial and extended recipes."""
from argparse import ArgumentParser
from hashlib import sha256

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


def main(check):
    rows = programs()
    output(ROOT/"programs.csv",rows,check)
    print(len(rows),"cases",sum(x["count"] for x in rows),"overwrites",
          sum(x["before"]-x["after"] for x in rows),"terms removed")


if __name__=="__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--check",action="store_true")
    main(cli.parse_args().check)
