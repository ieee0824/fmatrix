"""Apply unchanged center, extension and early-output rules to disjoint panels."""
from argparse import ArgumentParser
from struct import pack, pack_into, unpack_from
import subprocess

from armprobe.report import require
from emit_fixed import read_case
from row_compact import read
from row_emit_plan import digest,readers
from row_match import FIXTURES
from row_order import output
from row_pairs512_plan import payload
from transfer_data import BASE,ROOT,cases,metadata

EXE = BASE/"build/arborplan-transfer"


def transform(rec,a,b,y,plans,stages):
    m = int(rec["m"])
    out = subprocess.run([EXE,"-extend"],input=pack("<II",m,128)+a,
                         stdout=subprocess.PIPE,check=True).stdout
    hint,after,n = unpack_from("<IIH",out)
    base,extra = out[10:282],out[282:]
    require(len(extra)==n*2 and len(base)==272,"extra list")
    aux = payload(hint,after,extra,base)
    row = dict(rec,hint=hint,after=after,extra=n,recipe_sha=digest(aux))
    frame = bytearray(bytes(64)+a+b+y+bytes(-len(y)%32)+aux)
    rec2 = dict(case=rec["case"],base=base[0],count=n,hex=extra.hex())
    c = read_case(row,rec2,bytes(frame))
    chunks = readers(c,c.name,row,plans,stages)
    block = len(aux)+16+sum(map(len,chunks))
    frame += pack("<4I",*map(len,chunks))+b"".join(chunks)
    frame += bytes(-len(frame)%32)
    require(len(frame)+20<=4<<20,"input RAM limit")
    pack_into("<3I",frame,0,0x314d4d50,len(frame),1)
    pack_into("<5I",frame,32,len(frame)-32,m,128,4,block)
    return dict(row,aux_B=block,frame_B=len(frame),frame=digest(frame),distinct=len(set(chunks))),frame


def main(check,materialize):
    subprocess.run(["go","build","-o",EXE,"./cmd/arborplan"],cwd=BASE,check=True)
    if materialize:
        FIXTURES.mkdir(parents=True,exist_ok=True)
    roster,plans,stages = [],[],[]
    for data,rec in zip(cases(),read(ROOT/"inputs.csv"),strict=True):
        name,band,a,b,y = data
        require(rec=={k:str(v) for k,v in metadata(*data).items()},"input "+name)
        row,frame = transform(rec,a,b,y,plans,stages)
        if materialize:
            path = FIXTURES/(name+".pmm1")
            if not path.exists():
                with path.open("xb") as f:
                    f.write(frame)
            require(path.read_bytes()==frame,"different frame")
        roster.append(row)
        print(name,row["hint"],row["after"],row["frame_B"])
    require(len(roster)==23 and len(plans)==207 and sum(r["frame_B"] for r in roster)<96<<20,
            "frame roster")
    for key,items in (("cases",roster),("plans",plans),("stages",stages)):
        output(ROOT/(key+".csv"),items,check)


if __name__=="__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--check",action="store_true")
    cli.add_argument("--frames",action="store_true")
    args = cli.parse_args()
    main(args.check,args.frames)
