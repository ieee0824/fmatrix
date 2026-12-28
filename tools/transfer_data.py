"""Disjoint numerical validation panels. The archives and full frames stay in build/."""
from argparse import ArgumentParser
from collections import Counter,deque
from hashlib import sha256
from pathlib import Path
from random import Random
from struct import pack
import subprocess
from tempfile import TemporaryDirectory
from zipfile import ZipFile

from armprobe.report import require
from row_order import output

BASE = Path(__file__).resolve().parents[1]
ROOT = BASE/"results/row-order/transfer"
SOURCES = {
    "mfeat": ("https://archive.ics.uci.edu/static/public/72/multiple%2Bfeatures.zip",
               "898a50a7637f1ed5a8cee2493aaa0e7f4d52795c412f59b0969ec7c3046ee7bd"),
    "isolet": ("https://archive.ics.uci.edu/static/public/54/isolet.zip",
                "fe2e0d45f1057d112e051d309070992fc178e7f6922cc7b4e8b2bd310303a053"),
    "letters": ("https://archive.ics.uci.edu/static/public/59/letter%2Brecognition.zip",
                 "3b5f07a334697b6cace4fbae22940393a18fee596e73f68d97ce5973d52dc60f")
}
WIDTHS = (3,4,7,8,11,12,15,16)
BANDS = dict(multiple=4,spoken=5,letters=2,width=8,mixed=4)


def archive(key,fetch=False):
    url,expected = SOURCES[key]
    path = BASE/"build"/("trit-"+key+".zip")
    if not path.exists() and fetch:
        path.parent.mkdir(exist_ok=True)
        with TemporaryDirectory(dir=path.parent) as d:
            temp = Path(d)/"data.zip"
            subprocess.run(["curl","-fsSL","--proto","=https","--max-time","120",
                            "--max-filesize","18000000","--output",temp,url],check=True)
            require(sha256(temp.read_bytes()).hexdigest()==expected,"unexpected download")
            path.hardlink_to(temp)
    require(sha256(path.read_bytes()).hexdigest()==expected,"archive "+key)
    return path


def lines(key,file):
    with ZipFile(archive(key)) as data:
        raw = data.read(file)
    if file.endswith(".Z"):
        raw = subprocess.run(["gzip","-dc"],input=raw,stdout=subprocess.PIPE,check=True).stdout
    return raw.splitlines()


def panels(name,band,rows):
    n = len(rows[0])
    require(all(len(r)==n and set(r)<={0,1} for r in rows),"binary")
    for j in range(0,n,128):
        yield "transfer-"+name+"-"+str(j//128),band,[r[j:j+128].ljust(128,b"\0") for r in rows]


def public():
    for name,n in (("fac",216),("pix",240)):
        raw = lines("mfeat","mfeat-"+name)
        rows = [list(map(int,r.split())) for r in raw[::2]]
        require(len(raw)==2000 and all(len(v)==n for v in rows),name)
        threshold = [sorted(col)[499] for col in zip(*rows)] if name=="fac" else [2]*n
        yield from panels(name,"multiple",[bytes(v>t for v,t in zip(r,threshold)) for r in rows])
    raw = lines("isolet","isolet5.data.Z")
    rows = [bytes(float(x)>0 for x in line.split(b",")[:-1]) for line in raw]
    require(len(rows)==1559 and len(rows[0])==617,"isolet5")
    yield from panels("isolet","spoken",rows)
    raw = lines("letters","letter-recognition.data")
    rows = []
    for line in raw[:8192:2]:
        codes = list(map(int,line.split(b",")[1:]))
        require(len(codes)==16 and all(0<=x<16 for x in codes),"letter code")
        rows.append(bytes(int(v==j) for v in codes for j in range(16)))
    require(len(raw)==20000 and len(rows)==4096,"letters")
    yield from panels("letters","letters",rows)


def varied(widths,seed):
    rng = Random(seed)
    for t in widths:
        row = bytearray(128)
        for j in rng.sample(range(128),t):
            row[j] = 1
        yield bytes(row)


def artificial():
    m = 4093
    for t in WIDTHS:
        yield "transfer-width-"+str(t),"width",list(varied([t]*m,12415+t))
    base = list(varied((WIDTHS[i%8] for i in range(m)),230701))
    queues = {w:deque(i for i,row in enumerate(base) if sum(row)==w) for w in WIDTHS}
    blocks = []
    while len(blocks)<m:
        for w in WIDTHS:
            q = queues[w]
            blocks.extend(q.popleft() for _ in range(min(32,len(q))))
    random = list(range(m))
    Random(5751).shuffle(random)
    for name,perm in (("cycle",range(m)),("reverse",range(m-1,-1,-1)),("blocks",blocks),("shuffle",random)):
        require(sorted(perm)==list(range(m)),"permutation")
        yield "transfer-mixed-"+name,"mixed",[base[j] for j in perm]


def cases():
    for i,(name,band,rows) in enumerate((*public(),*artificial())):
        # Four physical permutations share the same RHS, including signed endpoints.
        rng = Random(39753+(0 if band=="mixed" else i+1))
        b = [-128,127,0,-1]+[rng.randrange(-128,128) for _ in range(508)]
        y = bytearray()
        for row in rows:
            idx = [4*j for j,x in enumerate(row) if x]
            y.extend(pack("<4i",*(sum(b[j+t] for j in idx) for t in range(4))))
        yield name,band,b"".join(rows),bytes(v&255 for v in b),bytes(y)


def metadata(name,band,a,b,y):
    m = len(a)//128
    require(128*m==len(a) and len(b)==512 and len(y)==16*m,"arrays")
    widths = [sum(a[i:i+128]) for i in range(0,len(a),128)]
    return dict(case=name,band=band,m=m,k=128,degree=0,nnz=sum(widths),minimum=min(widths),maximum=max(widths),
                inputs=sha256(a+b).hexdigest(),answer=sha256(y).hexdigest())


def main(check,fetch):
    for k in SOURCES:
        archive(k,fetch)
    records = []
    paired = set()
    for name,band,a,b,y in cases():
        records.append(metadata(name,band,a,b,y))
        if band=="mixed":
            pairs = sorted((a[8*i:8*i+128],y[i:i+16]) for i in range(0,len(y),16))
            paired.add(sha256(b+b"".join(u+v for u,v in pairs)).hexdigest())
    require(len(paired)==1 and Counter(r["band"] for r in records)==BANDS and
            len({r["inputs"] for r in records})==23,"panels")
    output(ROOT/"inputs.csv",records,check)
    print(len(records),"panels",sum(r["m"] for r in records),"rows")


if __name__=="__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--check",action="store_true")
    cli.add_argument("--fetch",action="store_true",help="download missing UCI archives into build/")
    args = cli.parse_args()
    main(args.check,args.fetch)
