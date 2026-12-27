"""Exact signed shifts on arbitrary binary rows, including two interleaved shifts."""
import csv
import io
import struct
import subprocess
from argparse import ArgumentParser
from array import array
from pathlib import Path
from random import Random

from armprobe.product_cases import Problem, frame
from armprobe.report import require
import factor_inputs
import row_colex
from row_compact import read
import row_digits
import row_match
from row_order import output
import row_recovery

ROOT = row_colex.ROOT.parent/"translate"
REPO = Path(__file__).resolve().parents[1]
SEED = 2026122771
TAKE = ("colex-12-4", "colex-16-4", "colex-17-6", "colex-22-4")
CONTROLS = ("dense","direct-or-csr","lut4","lut8","split","work")
MODES = ("literal","forward","signed","anchor","delta","window","pair","blend","count","prefix")
NAMES = CONTROLS+MODES+("pair-go","window-go")
PAIRS = [(b,a) if a == b+"-go" else (a,b) for i,a in enumerate(NAMES) for b in NAMES[:i]]
PRIMARY = " ".join(a+"/"+b for a,b in PAIRS if a in MODES and
                   (b in CONTROLS or b in ("literal","forward","signed","delta","pair","window","anchor")
                    or b == a+"-go"))
FIXTURES = row_match.FIXTURES


def adversary(blocks):
    # Each S_i is the family of subsets of four symbols containing i.
    s = [sum(1<<(j-1) for j in range(1,16) if j>>i & 1) for i in range(4)]
    p, q = 1<<15, 1<<16
    word = [s[0],s[1],s[2],0,s[2]|p|q,s[3]|p|q]+[x|p for x in s]
    return [v|(j<<17)|((j<<30) if i&1 else 0) for j in range(blocks) for i,v in enumerate(word)]


def window(blocks):
    for j in range(blocks):
        gray = j^(j>>1)
        high = sum(1<<(108+2*k+(gray>>k & 1)) for k in range(10))
        for i in range(64):
            yield 1<<i | sum(1<<(64+(i+v)%44) for v in range(5)) | high


def designed():
    for blocks in (47,511,6553):
        yield "alternating",str(blocks),43,adversary(blocks)
    for blocks in (127,1023):
        yield "sliding",str(blocks),128,list(window(blocks))
    for period in (64,65):
        yield "cycle",str(period),128,[1<<(i%period) for i in range(8192)]
    for h in (10,15):
        plain = list(range(1<<h))
        opposite = [z for i in range(1<<(h-1)) for z in (i,(1<<h)-1-i)]
        require(sorted(opposite)==plain,"different cube")
        yield "cube",str(h),h,plain
        yield "opposite",str(h),h,opposite
    yield "gray","10",10,[i^(i>>1) for i in range(1024)]
    base = [Random(SEED+i).getrandbits(112) for i in range(64)]
    for f,label in enumerate(("normal","negative","backward","both")):
        rows = []
        for j in range(64):
            flip = (1<<112)-1 if j%2 and f&1 else 0
            order = reversed(base) if j%2 and f&2 else base
            rows.extend((x^flip)|(j<<112) for x in order)
        yield "oriented",label,128,rows


def build(name, label, k, masks):
    m = len(masks)
    require(all(0 <= x < 1<<k for x in masks),"column out of range")
    a = array("b", (x>>j & 1 for x in masks for j in range(k)))
    b = array("b",Random(SEED+17*m+31*k).randbytes(4*k))
    b[:4] = array("b",(-128,127,0,1))
    case = f"tr-{name}-{label}"
    payload,ih,ah = frame(Problem(case,m,k,4,a,b))
    raw = bytearray(32)+payload
    struct.pack_into("<3I",raw,0,0x314d4d50,len(raw),1)
    weights = [x.bit_count() for x in masks]
    row = dict(case=case,suite="designed",source=name,layout=label,m=m,k=k,n=4,
               nnz=sum(weights),minimum=min(weights),degree=max(weights),inputs=ih,answer=ah)
    factor_inputs.check(raw,row)
    (FIXTURES/(case+".pmm1")).write_bytes(raw)
    return row


def fixtures(write):
    for row in row_digits.archive(write).values():
        bucket = "synthetic" if row["source"] in ("synth","variable") else "public"
        yield dict(case=row["case"],suite=bucket,**{key:row[key] for key in
                   ("source","layout","m","k","n","nnz","minimum","degree","inputs","answer")})
    src = row_colex.archive()
    for name in TAKE:
        v = src[name]
        path = FIXTURES/(name+".pmm1")
        if write and not path.exists():
            path.write_bytes(row_colex.make(int(v["k"]),int(v["degree"]))[1])
        yield dict(case=name,suite="colex",source="colex",layout=v["degree"],
                   **{key:v[key] for key in ("m","k","n","nnz")},minimum=v["degree"],
                   degree=v["degree"],inputs=v["inputs"],answer=v["answer"])
    for spec in designed():
        yield build(*spec)


def prepare(check):
    FIXTURES.mkdir(parents=True,exist_ok=True)
    items = list(fixtures(True))
    require(len(items)==84,"unexpected roster")
    output(ROOT/"cases.csv",items,check)
    proc = subprocess.run(["go","run","./tools/translatecheck"]+
                          [str(FIXTURES/(r["case"]+".pmm1")) for r in items],
                          cwd=REPO,stdout=subprocess.PIPE,check=True,text=True)
    rows = list(csv.DictReader(io.StringIO(proc.stdout)))
    output(ROOT/"profiles.csv",rows,check)


def archive(write=False):
    items = read(ROOT/"cases.csv")
    refs = {r["case"]:r for r in items}
    require(len(items)==len(refs)==len({r["inputs"] for r in items})==84,"translation inputs")
    if write:
        if any(not (FIXTURES/(r["case"]+".pmm1")).is_file() for r in items):
            output(ROOT/"cases.csv",fixtures(True),True)
        for r in items:
            factor_inputs.check((FIXTURES/(r["case"]+".pmm1")).read_bytes(),r)
    rows = read(ROOT/"profiles.csv")
    profiles = {(p["case"],p["method"]):p for p in rows}
    require(len(rows)==len(profiles)==84*(2+len(MODES)),"translation profile roster")
    for name,r in refs.items():
        m,z = int(r["m"]),int(r["nnz"])
        for method in ("split","work")+MODES:
            p = profiles[name,method]
            r[method] = p
            if method not in MODES:
                continue
            require(int(p["work_B"])==0 and int(p["reads"])+int(p["literals"])==m,"translation outputs")
            records,literal,alt = (int(p[k]) for k in ("records","literals","alternating"))
            runs = records-literal
            require(0<=alt<=runs and 0<=literal<=records<=m,"translation records")
            terms = int(p["adds"])-int(p["reads"])
            require(terms>=0 and int(p["left_B"])==terms+records+5*runs+alt,"translation format")
        require(int(r["literal"]["left_B"])==m+z,"literal cost")
        size = {x:int(r[x]["left_B"]) for x in MODES}
        require(size["window"]<=size["literal"] and size["delta"]<=min(size["signed"],size["anchor"])
                and size["anchor"]<=size["literal"] and size["pair"]<=size["delta"]
                and size["blend"]<=min(size["window"],size["pair"]) and size["prefix"]<=size["literal"],"feasible parsings")
        require(int(r["count"]["records"])<=min(int(r[x]["records"]) for x in MODES),"record minimum")
        if r["suite"]=="public" or r["suite"]=="synthetic":
            old = row_digits.costs(_previous()[name])
            for method in ("work","split"):
                require(costs(r)[method]==old[method],"inherited control changed")
        if r["source"]=="alternating":
            b=int(r["layout"])
            require(int(r["signed"]["records"])==8*b and int(r["count"]["records"])==8+(b-1).bit_length(),
                    "adversarial lower bounds")
    return refs


def _previous():
    if not hasattr(_previous,"rows"):
        _previous.rows=row_digits.archive()
    return _previous.rows


def costs(r):
    m,k,z=int(r["m"]),int(r["k"]),int(r["nnz"])
    stride=(k+15)&~15
    packed=m*((k+7)//8)
    out={"dense":(m*stride,4*stride),
         "direct-or-csr":(z if int(r["minimum"])==int(r["degree"]) else 2*z+4*m,0),
         "lut4":(packed,128*((k+3)//4)),"lut8":(packed,2048*((k+7)//8))}
    for name in NAMES[4:]:
        p=r[name.removesuffix("-go")]
        out[name]=int(p["left_B"]),int(p["work_B"])
    return out


def cap(label,r):
    x=label.removeprefix("setup-")
    m,k=int(r["m"]),int(r["k"])
    est=8*m*k+(64<<10)
    if x=="dense" and k%16==0:
        est=1024
    if x in CONTROLS[2:]:
        est=128*m+(128<<10)
    if x not in CONTROLS:
        est=1024*m+(128<<10)
    return max(1,min(2048,(24<<20)//est))


def check_plans(refs,plans,setup=False):
    require(refs.keys()==plans.keys(),"translation roster")
    for name,r in refs.items():
        wanted={("setup-" if setup else "")+x:v for x,v in costs(r).items()}
        require(wanted==plans[name],f"{name}: {plans[name]} != {wanted}")


class Pack:
    NAMES=tuple("setup-"+v for v in NAMES)
    PAIRS=[("setup-"+a,"setup-"+b) for a,b in PAIRS]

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
        prepare(args.check)
    cases=archive()
    if args.recovery:
        output(ROOT/"recovery.csv",row_recovery.recovery("row-translate","row-translate-pack",cases,PAIRS),args.check)
    print("validated",len(cases),"translation cases")
