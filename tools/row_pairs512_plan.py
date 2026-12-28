"""Reproduce extended recipes from the left matrix alone, with an independent pair oracle."""
from argparse import ArgumentParser
from hashlib import sha256
from struct import pack,unpack_from
import subprocess

from armprobe.report import require
from arbored_pairs_rival import extend
from rival_review_iv import center
from row_order import output
from row_sprout_arm import arbor, jobs_for as sprout_jobs

ROOT = arbor.ROOT.parent/"pairs512"
HOST = ROOT.parents[2]/"build/arborplan-extended"
SIZE = arbor.host.SIZE


def replay(rows,supports):
    size = (len(rows)+7)//8
    planes = [bytearray(size) for _ in supports]
    for i,ids in enumerate(rows):
        for j in ids:
            planes[j-1][i//8] |= 1<<(i%8)
    pairs = []
    extended,_,_ = extend([int.from_bytes(p,"little") for p in planes],supports,extra=pairs)
    return bytes(x for p in pairs for x in p),sum(v.bit_count() for v in extended)


def payload(before,after,extra,base):
    require(len(base)==SIZE and len(extra)%2==0 and 0<=len(extra)<=512 and after>=0 and
            after<=before-11*(len(extra)//2) and (not extra or base[0]==127),"extension size")
    require(all(x<y<=254 for x,y in zip(extra[::2],extra[1::2],strict=True)),"extra indices")
    block = bytearray(4*SIZE)
    block[:10] = pack("<IIH",before,after,len(extra)//2)
    block[10:10+len(extra)] = extra
    block[2*SIZE:3*SIZE] = base
    return bytes(block)


def make(c,items):
    row = items[1]
    data = (arbor.FIXTURES/(c+".pmm1")).read_bytes()
    m = int(row["m"])
    end = 64+128*m
    at = end+512+((16*m+31)&~31)
    out = subprocess.run([HOST,"-extend"],input=pack("<II",m,128)+data[64:end],
                         stdout=subprocess.PIPE,check=True).stdout
    before,after,n = unpack_from("<IIH",out)
    base,extra = out[10:10+SIZE],out[10+SIZE:]
    require(base==data[at+2*SIZE:at+3*SIZE] and n*2==len(extra) and
            before==int(row["hint"]),"different center, count or size")
    d,_,rows,supports = center(data,row)
    require(before==sum(map(len,rows)) and (extra,after)==replay(rows,supports),"different selected pairs")
    block = payload(before,after,extra,base)
    src = data[:at]+block+data[at+4*SIZE:]
    name = "pairs512-"+row["source"]
    path = arbor.FIXTURES/(name+".pmm1")
    if not path.exists():
        with path.open("xb") as f:
            f.write(src)
    require(src==path.read_bytes(),"changed pairs512 frame")
    full = dict(row,case=name,recipe_sha=sha256(block).hexdigest(),extra=n,after=after)
    return full,dict(case=name,base=d,count=n,after=after,hex=extra.hex())


def main(check):
    subprocess.run(["go","build","-o",HOST,"./cmd/arborplan"],cwd=ROOT.parents[2],check=True)
    jobs = sprout_jobs()
    cases,recipes = zip(*(make(c,job) for c,job in jobs.items()),strict=True)
    digest = sha256()
    for x,r in zip(cases,recipes,strict=True):
        digest.update(("arbor-"+x["source"]).encode()+bytes(1))
        digest.update(pack("<H",r["count"])+bytes.fromhex(r["hex"])+pack("<Q",r["after"]))
    require(digest.hexdigest()=="5f7b4b357cc85f4cf55816a117a4d04410cc2b2fd42faf030dc5c235f37deca9",
            "reference pair audit")
    output(ROOT/"cases.csv",cases,check)
    output(ROOT/"extra.csv",recipes,check)
    print("cases",len(cases),"pairs",sum(x["count"] for x in recipes),
          "before",sum(int(x["hint"]) for x in cases),"after",sum(x["after"] for x in cases))


if __name__=="__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--check",action="store_true")
    main(cli.parse_args().check)
