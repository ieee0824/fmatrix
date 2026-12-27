"""Compare one or two signed axes with exactly the same multiplication code."""
from argparse import ArgumentParser
from array import array
from collections import Counter
from random import Random
import os
import struct
import subprocess

from armprobe.product_cases import Problem, frame
from armprobe.report import require
import factor_inputs
import row_compact
import row_inside
import row_match
from row_order import output
import row_ragged
import row_recovery

BASE = row_inside.BASE
ROOT = row_ragged.ROOT.parent/"dual"
CONTROLS = ("dense","direct-or-csr","lut8","ragged","ragged-work","quick-r","left-r","left-work","left-any")
MODES = ("dual","dual-work","dual-i","dual-i-work")
NAMES = CONTROLS+MODES+("dual-go",)
FIELDS = ("case","suite","source","base","m","k","n","nnz","degree","minimum","inputs","answer","prime")
PROFILES = ("ragged","ragged-work","left-r","left-work","left-any")+MODES
PAIRS = [(b,a) if a == b+"-go" else (a,b) for i,a in enumerate(NAMES) for b in NAMES[:i]]
PRIMARY = (" ".join(a+"/"+b for a in MODES for b in CONTROLS)+
           " dual-work/dual dual-i-work/dual-i dual-i/dual dual-i-work/dual-work dual/dual-go")
GENERATORS = ("one","union","xor","paired","noise")
SEED = 2026122718
WIDTHS = (9,17,32,61)
SETS = dict(zip(MODES,("ragged","ragged-work","left-r","left-work")))


def cases():
    k = 64
    for t in WIDTHS:
        m = t*t
        rng = Random(SEED+t)
        indices = [(rng.randrange(t),rng.randrange(t)) for _ in range(k)]
        right = array("b",(rng.randrange(-128,128) for _ in range(4*k)))
        right[0:2] = array("b",(-128,127))
        operands = {key:array("b") for key in GENERATORS}
        for v in range(m):
            i,j = divmod(v,t)
            for col,(hi,lo) in enumerate(indices):
                h,l = i==hi,j==lo
                operands["one"].append(h if col%2==0 else l)
                operands["union"].append(h or l)
                operands["xor"].append(h!=l)
                operands["noise"].append((h or l) != (rng.randrange(64)==0))
                v0 = (i==indices[col%32][0] or j==indices[col%32][1])
                operands["paired"].append(v0 != (col>=32))
        for origin,left in operands.items():
            name = f"dual-{origin}-{t}"
            buf,ih,ah = frame(Problem(name,m,k,4,left,right))
            raw = bytearray(32)+buf
            struct.pack_into("<3I",raw,0,0x314d4d50,len(raw),1)
            deg = [sum(left[i:i+k]) for i in range(0,m*k,k)]
            r = dict(case=name,suite="designed",source=origin,base="grid-"+str(t),m=m,k=k,n=4,nnz=sum(deg),
                     degree=max(deg),minimum=min(deg),inputs=ih,answer=ah,prime=0)
            factor_inputs.check(raw,r)
            yield r,raw


def corpus(write):
    old = row_inside.archive(write)
    for r in old.values():
        yield {key:r[key] for key in FIELDS}
    for r,raw in cases():
        if write:
            (row_match.FIXTURES/(r["case"]+".pmm1")).write_bytes(raw)
        yield r


def generate():
    originals = row_inside.archive()
    records = list(corpus(True))
    request = []
    for r in records:
        path = (row_match.FIXTURES/(r["case"]+".pmm1")).relative_to(BASE)
        request.append(" ".join(map(str,(path,r["m"],r["k"]))))
    cmd = ["go","run","./tools/exploration/rivals/seventeenth/dualcheck"]
    lines = subprocess.run(cmd,text=True,cwd=BASE,stdout=subprocess.PIPE,check=True,
                           input="\n".join(request)+"\n").stdout.splitlines()
    require(len(records)==len(lines)==60,"dual jobs")
    for r,line in zip(records,lines,strict=True):
        values = list(map(int,line.split()))
        r["guards"]=values.pop()
        require(len(values)==len(PROFILES)*5,"dual dimensions")
        for i,name in enumerate(PROFILES):
            left,work,corrected,span,digits = values[i*5:i*5+5]
            for key,value in zip(("left","work","corrected","span","digits","encoded"),
                                 (left,work,corrected,span,digits,int(span!=0)),strict=True):
                r[name+"_"+key]=value
            original=originals.get(r["case"])
            if original and name in ("ragged","ragged-work","left-r","left-any"):
                for key in ("left","work","corrected","span","encoded"):
                    require(int(original[name+"_"+key])==r[name+"_"+key],"earlier control changed")
        verify(r)
    return records


def verify(r):
    m,k,d,lo = map(int,(r["m"],r["k"],r["degree"],r["minimum"]))
    fallback = m*d if d==lo else (m+2048)*((k+7)//8)
    def value(name,field):
        return int(r[name+"_"+field])
    def score(name):
        if not value(name,"encoded"):
            return (fallback,0,0)
        w = 8 if name.endswith("-work") else 0
        return (value(name,"left")+value(name,"work")+w*value(name,"corrected"),
                value(name,"corrected"),value(name,"span"))
    for name in PROFILES:
        q=value(name,"span")
        if q:
            work=0 if name.startswith(("dual-i","left-")) else 8*(q+(m+q-1)//q)
            require(value(name,"work")==work and 2<=q<m and score(name)[0]<fallback,
                    f"{r['case']}: invalid selection {name}")
        else:
            require(value(name,"left")+value(name,"work")==fallback+1,"wrong fallback header")
    require(0<=int(r["guards"])<=3,"guard flags")
    if int(r["guards"]):
        require(not value("ragged","encoded") and not value("dual","encoded"),"incorrect certified fallback")
    for a,b in SETS.items():
        require(score(a)<=score(b),f"{r['case']}: missing one-axis alternative {a} {b}")
    for name in ("dual","dual-i"):
        require(value(name,"corrected")>=value(name+"-work","corrected"),"price monotonicity")


def archive(write=False):
    rows = row_compact.read(ROOT/"profiles.csv")
    refs = {r["case"]:r for r in rows}
    require(len(rows)==len(refs)==len({r["inputs"] for r in rows})==60,"dual roster")
    for r,z in zip(rows,corpus(write),strict=True):
        require(all(r[v]==str(z[v]) for v in FIELDS),"dual corpus changed")
        verify(r)
    return refs


def predictor(name):
    return "ragged" if name=="quick-r" else name.removesuffix("-go")


def costs(r):
    m,k,d,lo,z = (int(r[n]) for n in ("m","k","degree","minimum","nnz"))
    stride=(k+15)&~15
    values={"dense":(m*stride,4*stride),"direct-or-csr":(z,0) if d==lo else (2*z+4*m,0),
            "lut8":(m*((k+7)//8),2048*((k+7)//8))}
    for key in NAMES[3:]:
        name = predictor(key)
        left,work = int(r[name+"_left"]),int(r[name+"_work"])
        if key=="quick-r" and int(r[name+"_encoded"]):
            work=0
        values[key] = left,work
    return values


def check_plans(refs,actual,setup=False):
    require(refs.keys()==actual.keys() and len(actual)==60,"dual plans")
    for name,r in refs.items():
        expected={("setup-" if setup else "")+x:v for x,v in costs(r).items()}
        require(expected==actual[name],f"{name}: {actual[name]} != {expected}")


def cap(method,r):
    name=method.removeprefix("setup-")
    if name in NAMES[3:]:
        return max(1,min(2048,(24<<20)//(896*int(r["m"])+(1<<20))))
    return row_ragged.cap(name,r)


class Pack:
    NAMES=tuple("setup-"+x for x in NAMES)
    PAIRS=[("setup-"+a,"setup-"+b) for a,b in PAIRS]

    @staticmethod
    def check_plans(refs,actual):
        check_plans(refs,actual,True)


if __name__=="__main__":
    ap=ArgumentParser(description=__doc__)
    ap.add_argument("--prepare",action="store_true")
    ap.add_argument("--check",action="store_true")
    args=ap.parse_args()
    if args.prepare:
        rows=generate()
        output(ROOT/"profiles.csv",rows,args.check)
        subprocess.run(["go","test","-count=1","-v","-timeout","10m","-run","^TestDualArchive$","./internal/indexpanel"],
                       check=True,cwd=BASE,env=dict(os.environ,FMATRIX_DUAL_ROOT=str(BASE)))
        for name,old in SETS.items():
            changes=Counter((r["suite"]=="designed",r[name+"_encoded"],
                             any(r[name+"_"+key]!=r[old+"_"+key] for key in ("span","left","corrected")))
                            for r in rows)
            print(name,changes)
    else:
        output(ROOT/"recovery.csv",row_recovery.recovery("row-biaxis","row-biaxis-pack",archive(),PAIRS),args.check)
