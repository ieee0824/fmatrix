"""Hold the C54 binary fixed, rotate shape families and archive every visit."""
import argparse
import csv
import gzip
import hashlib
import os
from pathlib import Path
import subprocess

from tern_product import ROOT, patch_profile, require

DEST = ROOT/"patch-repeat"
LOCAL = ROOT.parents[2]/"build/tern-r60"
BINARY = LOCAL.parent/"tern-patch"
DIGEST = "e0f2834c258347d56431838602e5bbe7c414b92ff379459c00c1dc1ff188a885"
PAIRS, FIRST, PASSES, BLOCKS, BATCH = 4, 4, 12, 3, 6
PHASES = ("mul","pack")
NAMES = "look30 look40 repair fastrepair pairfix copypairfix nine18 nine36 row8 dense".split()
RATES = tuple(f"p{x}" for x in range(10,21,2))
FAMILIES = {"pinned":r"128x1","vec8":r"(512|2048|4096|8192|65408)x1",
            "tile8":r"(128|512|2048|4096|8192|65408)x2"}


def specialist(k,n):
    return "tile8" if n==2 else "pinned" if k==128 else "vec8"


def order(visit):
    require(FIRST<=visit<FIRST+PASSES*BLOCKS,"bad visit")
    keys = list(FAMILIES)
    j = visit-FIRST
    if j%6>=3:
        keys.reverse()
    return keys[j%3:]+keys[:j%3]


def phases(visit):
    return PHASES if (visit-FIRST)%2==0 else PHASES[::-1]


def pattern(name):
    return r"^p(10|12|14|16|18|20)-[0-9]+x"+FAMILIES[name]+"$"


def execute(phase,visit,name,out):
    env = dict(os.environ,GOMAXPROCS="1")
    args = [BINARY,"-set","patch","-phase",phase,"-case",pattern(name),
            "-methods",",".join(NAMES+[name]),"-series",str(visit),
            "-pairs",str(PAIRS),"-target","3ms","-probe","450us"]
    subprocess.run(args,check=True,stdout=out,env=env)


def run(first):
    require(hashlib.sha256(BINARY.read_bytes()).hexdigest()==DIGEST,"benchmark binary changed")
    if first is None:
        for name in order(FIRST):
            execute("verify",FIRST,name,None)
        return
    require(first in range(FIRST,FIRST+PASSES*BLOCKS,BATCH),"batch start")
    LOCAL.mkdir(parents=True,exist_ok=True)
    paths = {(visit,phase):LOCAL/f"{phase}{visit}.csv"
             for visit in range(first,first+BATCH) for phase in phases(visit)}
    require(not any(p.exists() or (DEST/(p.name+".gz")).exists() for p in paths.values()),
            "preserve existing trial, restore complete visits before continuing")
    for (visit,phase),path in paths.items():
        with path.open("xb") as dest:
            header = None
            for name in order(visit):
                tmp = LOCAL/f"{phase}{visit}-{name}.part"
                with tmp.open("xb") as out:
                    execute(phase,visit,name,out)
                with tmp.open("rb") as src:
                    key = src.readline()
                    if header is None:
                        header = key
                        dest.write(header)
                    require(header==key and b"case" in key.strip().split(b","),"CSV header")
                    dest.write(src.read())
            print(phase,visit,"complete",flush=True)


def archive(first):
    from tern_patch_repeat import metadata, audit
    require(first in range(FIRST,FIRST+PASSES*BLOCKS,BATCH),"batch start")
    DEST.mkdir(exist_ok=True)
    book = patch_profile()
    reference = {p:metadata(p,book) for p in PHASES}
    for visit in range(first,first+BATCH):
        for phase in phases(visit):
            p = LOCAL/f"{phase}{visit}.csv"
            with p.open() as f:
                _,info = audit(list(csv.DictReader(f)),book,reference[phase],phase,visit)
            target = DEST/(p.name+".gz")
            payload = p.read_bytes()
            if not target.exists():
                with target.open("xb") as stream:
                    stream.write(gzip.compress(payload,mtime=0))
            require(gzip.decompress(target.read_bytes())==payload,"archive differs")
            print(phase,visit,info["count"],"ok",flush=True)


if __name__=="__main__":
    parser=argparse.ArgumentParser(description=__doc__)
    op=parser.add_mutually_exclusive_group(required=True)
    op.add_argument("--verify",action="store_true")
    op.add_argument("--run",type=int)
    op.add_argument("--archive",type=int)
    args=parser.parse_args()
    if args.archive is not None:
        archive(args.archive)
    else:
        run(args.run)
