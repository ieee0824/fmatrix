"""Rebuild 42 bounded frames and independently attest all 378 stage readers."""
from argparse import ArgumentParser
from collections import Counter
from hashlib import sha256
from struct import pack, pack_into, unpack_from

from armprobe.report import require
from emit_fixed import cases
from emit_four_words import scan_cost as four
from emit_half_words import scan_cost as half
from emit_packet import METHODS, assembly_counts, audit, before, global_wire, packets
from reclaim_table_words import table_cost
from row_compact import read
from row_match import FIXTURES
from row_order import output
from row_reclaim_plan import ROOT as OLD

ROOT = OLD.parent/"emit"
READERS = tuple(k+"-"+v for k in METHODS for v in ("a","c"))+("global",)


def digest(data):
    return sha256(data).hexdigest()


def make_frame(row, chunks):
    prev = (FIXTURES/(row["case"]+".pmm1")).read_bytes()
    require(digest(prev)==row["frame"] and len(chunks)==4, "frame source")
    m = int(row["m"])
    at = 64+128*m+512+((16*m+31)&~31)
    frame = bytearray(prev[:at+1088])
    require(digest(frame[at:])==row["recipe_sha"] and unpack_from("<I",frame,48)==(1088,),
            "retained controls")
    frame += pack("<4I",*map(len,chunks))+b"".join(chunks)
    aux = len(frame)-at
    frame += bytes(-len(frame)%32)
    require(len(frame)<=4<<20, "frame exceeds RAM input slot")
    for off,v in ((4,len(frame)),(32,len(frame)-32),(48,aux)):
        pack_into("<I",frame,off,v)
    return frame,aux


def stage_rows(name,task,parts):
    for i,(n,hist) in enumerate(parts):
        require(n>=0 and (i==0 or n>0) and sum(hist.values())>0,"empty stage")
        groups = sum((v+255)//256 for v in hist.values())
        yield dict(case=name,task=task,stage=i+1,delta=n,groups=groups,
                   rows=sum(hist.values()),terms=sum(t*v for t,v in hist.items()),
                   zeros=hist[0],widths=" ".join(f"{t}={v}" for t,v in sorted(hist.items())),
                   update=table_cost(n),scan_a=four(hist) if task!="global" else 0,scan_c=half(hist))


def record(name,reader,d,stages,packet,wire):
    field = "scan_a" if reader.endswith("-a") else "scan_c"
    return dict(case=name,method=reader,base=d,commands=sum(s["delta"] for s in stages),
                stages=len(stages),updates=sum(s["delta"]>0 for s in stages),
                groups=sum(s["groups"] for s in stages),rows=sum(s["rows"] for s in stages),
                terms=sum(s["terms"] for s in stages),zeros=sum(s["zeros"] for s in stages),
                bodies=sum(s["update"]+s[field] for s in stages),packet_B=len(packet),
                packet_sha=digest(packet),left_B=len(wire),left_sha=digest(wire))


def readers(c,name,row,plans,stages):
    """Append the nine canonical readers and return the four wire packets."""
    frozen = before(c)
    by_task = packets(c)
    require(tuple(by_task)==METHODS,"packet order")
    for task,(p,data) in by_task.items():
        a,h,stats = audit(c,p,data,frozen)
        assembly_counts(p,stats)
        parts = []
        start = 0
        for group in p.stages:
            parts.append((group.stop-start,Counter(len(ids) for _,ids in group.rows)))
            start = group.stop
        ss = list(stage_rows(name,task,parts))
        stages.extend(ss)
        for code,raw in (("A",a),("C",h)):
            r = record(name,task+"-"+code.lower(),c.d,ss,data,raw)
            require(r["rows"]==c.m and r["terms"]==p.terms and r["commands"]==p.n
                    and r["bodies"]==stats["body_"+code],"reader totals")
            plans.append(r)
    raw,hist = global_wire(c)
    ss = list(stage_rows(name,"global",[(0,hist)]))
    stages.extend(ss)
    g = record(name,"global",c.d+len(c.edges),ss,b"",raw)
    require(g["rows"]==c.m and g["terms"]==int(row["after"]),"full assignment")
    plans.append(g)
    chunks = [v[1] for v in by_task.values()]
    return chunks


def main(check,materialize):
    roster,plans,stages = [],[],[]
    for row,c in zip(read(OLD/"cases.csv"),cases(),strict=True):
        name = "emit-"+row["source"]
        require(c.name=="pairs512-"+row["source"] and c.m==int(row["m"]), "fixture")
        chunks = readers(c,name,row,plans,stages)
        frame,aux = make_frame(row,chunks)
        if materialize:
            path = FIXTURES/(name+".pmm1")
            if not path.exists():
                with path.open("xb") as f:
                    f.write(frame)
            require(path.read_bytes()==frame,"different stage frame")
        roster.append(dict(row,case=name,aux_B=aux,frame_B=len(frame),frame=digest(frame),
                           distinct=len(set(chunks))))
    require(len(roster)==42 and len(plans)==378 and sum(r["distinct"]==1 for r in roster)==22,
            "roster totals")
    for file,data in (("cases",roster),("plans",plans),("stages",stages)):
        output(ROOT/(file+".csv"),data,check)
    print(len(plans),"readers",len(stages),"stages including global",
          sum(r["aux_B"] for r in roster),"auxiliary bytes",max(r["frame_B"] for r in roster),"largest frame")


if __name__=="__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--check",action="store_true")
    cli.add_argument("--frames",action="store_true")
    args = cli.parse_args()
    main(args.check,args.frames)
