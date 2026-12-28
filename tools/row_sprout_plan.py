"""Prepare a size hint by giving the Go planner only the binary left matrix."""

from collections import Counter
from hashlib import sha256
from struct import iter_unpack, pack, unpack_from
import subprocess

from armprobe.report import require
from row_order import output
import row_quads_arm as quads
from row_quads_arm import arbor
from turns_rival_basis import columns,read_fixture

ROOT = quads.ROOT.parent/"sprout"
HOST = ROOT.parents[2]/"build/arborplan-sizes"
SIZE = arbor.host.SIZE


def uses(words,recipe):
    """Check the exact count and the number of active 32-row intersections."""
    n = len(words)
    flip = int.from_bytes(recipe[2:18],"little")
    planes = [x for x,z in columns([v^flip for v in words],128)]
    initial = sum(x.bit_count() for x in planes)
    total = active = 0
    for i in range(recipe[0]):
        x,y = recipe[18+2*i:20+2*i]
        require(x<y<128+i,"invalid recipe")
        pairing = planes[x]&planes[y]
        count = pairing.bit_count()
        require(count>=11,"infrequent merge")
        active += sum(v!=0 for v, in iter_unpack("<I",pairing.to_bytes(4*((n+31)//32),"little")))
        total += count
        planes[x] ^= pairing
        planes[y] ^= pairing
        planes.append(pairing)
    final = sum(x.bit_count() for x in planes)
    require(final==initial-total and final<=64*n-11*recipe[0],"training bound")
    return final,active


def make(c,job):
    plans,row,old,_ = job
    m = int(row["m"])
    src = bytearray((arbor.FIXTURES/(c+".pmm1")).read_bytes())
    # Same first two matrices and reference. Rebuild the auxiliary area
    # with only one reservation hint and the centered recipe. Keep the
    # existing recipe offset so every control uses the same frame.
    end = 64+128*m
    at = end+512+((16*m+31)&~31)
    raw = subprocess.run([HOST,"-sized"],input=pack("<II",m,128)+src[64:end],
                         stdout=subprocess.PIPE,check=True).stdout
    require(len(raw)==4+SIZE and src[at+2*SIZE:at+3*SIZE]==raw[4:],"different host rule set")
    words,_,_ = read_fixture(dict(row,case=row["source"]))
    hint,active = uses(words,raw[4:])
    require(hint==unpack_from("<I",raw)[0]==int(old["center"]["terms"])==
            int(plans["jump"]["terms"]),"wrong host count")
    block = bytearray(4*SIZE)
    block[:4] = raw[:4]
    block[2*SIZE:3*SIZE] = raw[4:]
    src[at:at+4*SIZE] = block
    name = "sprout-"+row["source"]
    path = arbor.FIXTURES/(name+".pmm1")
    if not path.exists():
        with path.open("xb") as f:
            f.write(src)
    require(path.read_bytes()==src,"changed frame")
    return dict(row,case=name,recipe_sha=sha256(block).hexdigest(),hint=hint,active=active)


def main(check):
    subprocess.run(["go","build","-o",HOST,"./cmd/arborplan"],cwd=ROOT.parents[2],check=True)
    jobs = quads.jobs_for(saved=True)
    rows = [make(c,j) for c,j in jobs.items()]
    require(Counter(r["band"] for r in rows)==arbor.host.BANDS,"bands")
    output(ROOT/"cases.csv",rows,check)
    print(len(rows),"hints",sum(r["hint"] for r in rows),"selector bytes",
          sum(r["active"] for r in rows),"active 32-row pair masks")


if __name__=="__main__":
    from argparse import ArgumentParser
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--check",action="store_true")
    main(cli.parse_args().check)
