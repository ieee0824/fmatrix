"""Cropped binary left tables, including prime lengths, with exact integer repair."""
from argparse import ArgumentParser
from array import array
from collections import Counter
from math import isqrt
import os
from pathlib import Path
import struct
import subprocess

from armprobe.product_cases import Problem, frame
from armprobe.report import require
from exploration.rivals.seventeenth.raggedcheck.oracle import solve as solve_axes
from exploration.rivals.seventeenth.modes.radix_oracle import solve as solve_digits
import factor_inputs
import row_compact
import row_match
from row_order import output
import row_radix
import row_recovery

ROOT = row_radix.ROOT.parent/"ragged"
SOURCES = {
    "nursery": "cart-nursery-864-original",
    "large": "cart-nursery-12960-original",
    "edit": "cart-nursery-12960-edit",
    "car": "digit-car-original",
    "balance": "digit-balance-original",
    "tic": "cart-tic-958-original",
    "mushroom": "cart-mushroom-512-original",
    "connect": "cart-connect-512-original",
    "functions": "digit-functions",
    "iid": "digit-iid",
}
CONTROLS = ("dense", "direct-or-csr", "lut4", "lut8", "axis", "axis-fast",
            "axis-work-fast", "radix", "radix-work")
MODES = ("ragged", "ragged-work")
NAMES = CONTROLS+MODES+("ragged-go",)
PAIRS = [(b,a) if (a,b) == ("ragged-go","ragged") else (a,b)
         for i,a in enumerate(NAMES) for b in NAMES[:i]]
PRIMARY = " ".join([a+"/"+b for a in MODES for b in CONTROLS]+
                   ["ragged-work/ragged", "ragged/ragged-go", "axis-fast/axis"])


def prime(m):
    return m >= 2 and all(m%d for d in range(2, isqrt(m)+1))


def sizes(m):
    p = next(s for s in range(m-2,1,-1) if prime(s))
    return (("full", m), ("last", m-1), ("prime", p), ("prefix", 3*m//4+1))


def corpus():
    refs = row_radix.archive(True)
    for origin, base in SOURCES.items():
        src = refs[base]
        data = (row_match.FIXTURES/(base+".pmm1")).read_bytes()
        factor_inputs.check(data,src)
        rows,k = int(src["m"]),int(src["k"])
        start = 64+((rows*k+31)&~31)
        right = array("b", data[start:start+4*k])
        for style,m in sizes(rows):
            name = "ragged-"+origin+"-"+style
            left = array("b", data[64:64+m*k])
            p = Problem(name,m,k,4,left,right)
            buf,ih,ah = frame(p)
            raw = bytearray(32)+buf
            struct.pack_into("<3I", raw, 0, 0x314d4d50, len(raw), 1)
            deg = [sum(left[i:i+k]) for i in range(0,m*k,k)]
            r = dict(case=name,suite=style,source=origin,base=base,m=m,k=k,n=4,nnz=sum(deg),
                     degree=max(deg),minimum=min(deg),inputs=ih,answer=ah,prime=int(prime(m)))
            factor_inputs.check(raw,r)
            if style == "full":
                require(ih==src["inputs"] and ah==src["answer"],"full corpus changed")
            (row_match.FIXTURES/(name+".pmm1")).write_bytes(raw)
            yield r,bytes(left)


def record(r,key,solution,c):
    m,k,d,lo = (int(r[x]) for x in ("m","k","degree","minimum"))
    left,work = (m*d,0) if d==lo else (m*((k+7)//8),2048*((k+7)//8))
    score,errors,q = solution or (-1,0,0)
    ok = solution is not None and score<left+work
    area = 8*(q+(m+q-1)//q) if q else 0
    total = score-(c-3)*errors
    item = dict(encoded=int(ok), left=total-area if ok else left+1,
                work=area if ok else work, corrected=errors if ok else 0, span=q if ok else 0,
                score=score, proposal=total, proposal_writes=errors, proposal_span=q)
    r.update({key+"_"+k:v for k,v in item.items()})


def generate():
    result = []
    for r,x in corpus():
        m,k = r["m"],r["k"]
        axes = solve_axes(x,m,k,True)
        joint = solve_digits(x,m,k)
        short = solve_axes(x,m,k)
        for c,suffix in ((3,""),(11,"-work")):
            require(axes[c] is None or short[c] <= axes[c], "lost a complete grid")
            require((axes[c] is None) == bool(r["prime"]), "factor count")
            for key,solution in (("axis",axes[c]), ("radix",joint[c]), ("ragged",short[c])):
                record(r,key+suffix,solution,c)
        require(r["ragged_proposal"] <= r["ragged-work_proposal"] and
                r["ragged_proposal_writes"] >= r["ragged-work_proposal_writes"],"price order")
        print("checked",r["case"],m, short[3], short[11],flush=True)
        result.append(r)
    return result


def archive(write=False):
    rows = row_compact.read(ROOT/"profiles.csv")
    refs = {r["case"]:r for r in rows}
    require(len(rows)==len(refs)==len({r["inputs"] for r in rows})==40,"ragged roster")
    if write:
        names = []
        for r,_ in corpus():
            names.append(r["case"])
            require(all(refs[r["case"]][k]==str(v) for k,v in r.items()),"ragged input changed")
        require(names==list(refs),"ragged order")
    return refs


def predictor(name):
    return name.removesuffix("-go").removesuffix("-fast")


def costs(r):
    m,k,d,lo,z = (int(r[n]) for n in ("m","k","degree","minimum","nnz"))
    stride = (k+15)&~15
    size = m*((k+7)//8)
    values = {"dense":(m*stride,4*stride), "direct-or-csr":(z,0) if d==lo else (2*z+4*m,0),
              "lut4":(size,128*((k+3)//4)), "lut8":(size,2048*((k+7)//8))}
    for name in NAMES[4:]:
        label = predictor(name)
        values[name] = int(r[label+"_left"]), int(r[label+"_work"])
    return values


def check_plans(refs,actual,setup=False):
    require(refs.keys()==actual.keys() and len(actual)==40,"ragged plans")
    for name,r in refs.items():
        expected = {("setup-" if setup else "")+x:v for x,v in costs(r).items()}
        require(actual[name]==expected,f"{name}: {actual[name]} != {expected}")


def cap(method,r):
    name = method.removeprefix("setup-")
    if name.startswith("ragged"):
        return max(1,min(2048,(24<<20)//(160*int(r["m"])+(128<<10))))
    return row_radix.cap(name,r)


class Pack:
    NAMES = tuple("setup-"+x for x in NAMES)
    PAIRS = [("setup-"+a,"setup-"+b) for a,b in PAIRS]

    @staticmethod
    def check_plans(refs,actual):
        check_plans(refs,actual,True)


if __name__ == "__main__":
    ap = ArgumentParser(description=__doc__)
    ap.add_argument("--prepare",action="store_true")
    ap.add_argument("--check",action="store_true")
    args = ap.parse_args()
    if args.prepare:
        profiles = generate()
        output(ROOT/"profiles.csv",profiles,args.check)
        base = Path(__file__).resolve().parents[1]
        env = dict(os.environ,FMATRIX_RAGGED_ROOT=str(base))
        subprocess.run(["go","test","-count=1","-v","-run","^TestRaggedOracle$","./internal/indexpanel"],
                       check=True,cwd=base,env=env)
        for mode in ("axis","radix",*MODES):
            print(mode,Counter(r["suite"] for r in profiles if r[mode+"_encoded"]))
    else:
        output(ROOT/"recovery.csv",row_recovery.recovery("row-ragged","row-ragged-pack",archive(),PAIRS),
               args.check)
