"""All a-subsets, one colex output order and identical signed four-column inputs."""
from argparse import ArgumentParser
from array import array
from hashlib import sha256
from math import comb
from random import Random
from struct import pack_into
import sys

from armprobe.report import require
import factor_inputs
from row_compact import read
import row_match
from row_order import output

ROOT = row_match.ROOT.parents[1]/"colex"
SHAPES = [(n,a) for n in (8,12,16,17,19,22) for a in (3,4,6,8,11) if 2*a<=n]
CONTROLS = ("dense","direct","lut8","lookup")
RUNS = ("path","broom","wide","jump")
NAMES = CONTROLS+RUNS+tuple(v+"-table" for v in RUNS)+("star","tree","short","half","long","broom-go","half-go")
PAIRS = [(x,y) if not x.endswith("-go") else (y,x) for i,x in enumerate(NAMES) for y in NAMES[:i]]
# Retain all 171 directions on the fixed 22 shapes. The four controls
# do not assume that rows enumerate all masks of the same weight.
PRIMARY = " ".join(a+"/"+b for a,b in PAIRS)
SEED = 2026122721


def make(n,a):
    m = comb(n,a)
    rng = Random(SEED+23*n+a)
    rhs = array("b",(rng.randrange(-128,128) for _ in range(4*n)))
    rhs[:4] = array("b",(-128,127,0,1))
    # Literal mask enumeration and addition, independent of column
    # exchanges, binomial ranking and the two lookup tables in the product.
    left = bytearray()
    answer = array("i")
    for z in range(1<<n):
        if z.bit_count()!=a:
            continue
        v = [0,0,0,0]
        for j in range(n):
            x = (z>>j)&1
            left.append(x)
            if x:
                for lane in range(4):
                    v[lane] += rhs[j*4+lane]
        answer.extend(v)
    require(len(left)==n*m and len(answer)==4*m and answer.itemsize==4,"answer shape")
    if sys.byteorder!="little":
        answer.byteswap()
    raw = bytearray(64)
    for field in (left,rhs.tobytes(),answer.tobytes()):
        raw.extend(field)
        raw.extend(bytes(-len(raw)%32))
    pack_into("<3I",raw,0,0x314d4d50,len(raw),1)
    pack_into("<4I",raw,32,len(raw)-32,m,n,4)
    row = dict(case=f"colex-{n}-{a}",suite=f"take-{a}",m=m,k=n,n=4,degree=a,nnz=a*m,intervals=a*(n-a),
               inputs=sha256(left+rhs.tobytes()).hexdigest(),answer=sha256(answer).hexdigest())
    factor_inputs.check(raw,row)
    return row,raw


def generate():
    row_match.FIXTURES.mkdir(exist_ok=True,parents=True)
    for n,a in SHAPES:
        row,raw = make(n,a)
        (row_match.FIXTURES/(row["case"]+".pmm1")).write_bytes(raw)
        yield row


def archive(write=False):
    rows = read(ROOT/"cases.csv")
    require(len(rows)==len(SHAPES)==len({r["inputs"] for r in rows})==22,"colex cases")
    for r,(n,a) in zip(rows,SHAPES,strict=True):
        require(r["case"]==f"colex-{n}-{a}" and r["suite"]==f"take-{a}" and int(r["m"])==comb(n,a)
                and int(r["k"])==n and int(r["degree"])==a and int(r["n"])==4
                and int(r["intervals"])==a*(n-a) and int(r["nnz"])==a*comb(n,a),"colex manifest")
        if write:
            row_match.FIXTURES.mkdir(exist_ok=True,parents=True)
            path = row_match.FIXTURES/(r["case"]+".pmm1")
            if not path.exists():
                new,data = make(n,a)
                require(all(r[k]==str(v) for k,v in new.items()),"new reference")
                path.write_bytes(data)
            factor_inputs.check(path.read_bytes(),r)
    return {r["case"]:r for r in rows}


def costs(r):
    n,a,m=map(int,(r["k"],r["degree"],r["m"]))
    stride=(n+15)&~15
    l=n//2
    d=a*(n-a)
    out={"dense":(m*stride,4*stride),"direct":(m*a,0),
         "lut8":(m*((n+7)//8),2048*((n+7)//8)),
         "lookup":(3+4*m,8*((1<<l)+(1<<(n-l))))}
    for x,e in zip(RUNS,(n-1,n-1,d,n),strict=True):
        out[x]=(3+8*d,0)
        out[x+"-table"]=(3+8*d+2*e,16*e)
    for x,e in (("star",n-1),("tree",n+a-2)):
        out[x]=(3+8*(m-1)+2*e,16*e)
    for x,p in (("short",l-2),("half",l),("long",l+2)):
        low=sum(p-i+1 for i in range(1,min(a,p)+1))
        high=sum(comb(n-p,i) for i in range(min(n-p,a)+1))
        entries=sum(comb(p,i) for i in range(min(a,p)+1))
        out[x]=(3+4*(low+high),8*(entries+min(a,n-p)+1))
    out["broom-go"]=out["broom"]
    out["half-go"]=out["half"]
    return out


def cap(label,r):
    name=label.removeprefix("setup-")
    est=8*int(r["m"])*int(r["k"])+(64<<10)
    if name=="dense" and int(r["k"])%16==0:
        est=1024
    elif name not in CONTROLS:
        est=4*costs(r)[name][0]+(16<<10)
    return max(1,min(2048,(24<<20)//est))


def check_plans(refs,plans,setup=False):
    require(refs.keys()==plans.keys(),"colex roster")
    for name,r in refs.items():
        expected={("setup-" if setup else "")+x:v for x,v in costs(r).items()}
        require(expected==plans[name],f"{name}: {plans[name]} != {expected}")


class Pack:
    NAMES=tuple("setup-"+v for v in NAMES)
    PAIRS=[("setup-"+x,"setup-"+y) for x,y in PAIRS]

    @staticmethod
    def check_plans(refs,plans):
        check_plans(refs,plans,True)


if __name__=="__main__":
    ap=ArgumentParser(description=__doc__)
    ap.add_argument("--prepare",action="store_true")
    ap.add_argument("--check",action="store_true")
    ap.add_argument("--recovery",action="store_true")
    args=ap.parse_args()
    if args.prepare:
        output(ROOT/"cases.csv",generate(),args.check)
    refs=archive()
    if args.recovery:
        import row_recovery
        output(ROOT/"recovery.csv",row_recovery.recovery("row-colex","row-colex-pack",refs,PAIRS),args.check)
    print("validated",len(refs),"colex shapes")
