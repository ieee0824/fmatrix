"""Matched full and complement tables on every 128-column translation case and a size sweep."""
from argparse import ArgumentParser
from random import Random

from armprobe.report import require
import factor_inputs
from row_compact import read
from row_order import output
import row_recovery
import row_translate as base

ROOT=base.ROOT.parent/"partial"
NAMES=tuple("dense direct-or-csr lut4 lut8 fast4 build8 wide16 half15 half14 mixed16 mixed15 half16 wide16-go half15-go half14-go".split())
CONTROLS=NAMES[:7]
MODES=NAMES[7:12]
PAIRS=[(b,a) if a==b+"-go" else (a,b) for j,a in enumerate(NAMES) for b in NAMES[:j]]
PRIMARY=" ".join(a+"/"+b for a,b in PAIRS if a in MODES or a in ("fast4","build8","wide16"))
SHAPES={"A": (8,2048), "B": (7,2048), "C": (8,1024), "D": (16,256)}
LAYOUTS=dict(zip(NAMES[2:12],("DD","AA","DD","AA","AA","AB","BB","AC","BC","CC"),strict=True))
LENGTHS=(64,256,1024,4096,16384,65535)
KINDS=("uniform","four","almost","opposite")
SEED=2026122793


def rows(kind,m):
    rng=Random(SEED+17*m+KINDS.index(kind))
    ones=(1<<128)-1
    for i in range(m):
        if kind=="uniform":
            yield rng.getrandbits(128)
        elif kind=="four":
            yield sum(1<<j for j in rng.sample(range(128),4))
        elif kind=="almost":
            yield ones^sum(1<<j for j in rng.sample(range(128),8))
        else:
            if i%2==0:
                prev=rng.getrandbits(128)
            yield prev if i%2==0 else ones^prev


def fixtures():
    base.archive(True)
    for r in read(base.ROOT/"cases.csv"):
        if int(r["k"])==128:
            yield r
    for m in LENGTHS:
        for kind in KINDS:
            r=base.build("subsets",f"{kind}-{m}",128,list(rows(kind,m)))
            r.update(suite="scale",source=kind,layout="paired" if kind=="opposite" else "random")
            yield r


def archive(write=False):
    data=read(ROOT/"cases.csv")
    cases={r["case"]:r for r in data}
    require(len(data)==len(cases)==len({r["inputs"] for r in data})==47,"partial roster")
    expected={r["case"]:r for r in read(base.ROOT/"cases.csv") if int(r["k"])==128}
    require(len(expected)==23 and all(cases[k]==r for k,r in expected.items()),"different base inputs")
    if write and any(not (base.FIXTURES/(n+".pmm1")).is_file() for n in cases):
        output(ROOT/"cases.csv",fixtures(),True)
    for n,r in cases.items():
        require(int(r["k"])==128 and int(r["n"])==4 and 0<int(r["m"])<=65535,"partial shape")
        if r["suite"]=="scale":
            require(n==f"tr-subsets-{r['source']}-{r['m']}" and r["source"] in KINDS and
                    int(r["m"]) in LENGTHS,"scale case")
        if write:
            factor_inputs.check((base.FIXTURES/(n+".pmm1")).read_bytes(),r)
    return cases


def layout(label):
    forms=LAYOUTS[label.removesuffix("-go")]
    return tuple(sum(SHAPES[f][j] for f in forms) for j in (0,1))


def costs(r):
    m,z=int(r["m"]),int(r["nnz"])
    out={"dense":(128*m,512),
         "direct-or-csr":(z if r["minimum"]==r["degree"] else 2*z+4*m,0)}
    out.update({v:(16*m,8*layout(v)[1]) for v in NAMES[2:]})
    return out


def cap(label,r):
    v=label.removeprefix("setup-")
    if v in NAMES[:2]:
        return base.cap(label,r)
    return max(1,min(2048,(24<<20)//(128*int(r["m"])+(128<<10))))


def check_plans(refs,plans,setup=False):
    require(refs.keys()==plans.keys(),"partial plans")
    for n,r in refs.items():
        expected={("setup-" if setup else "")+k:v for k,v in costs(r).items()}
        require(expected==plans[n],f"{n}: {expected} != {plans[n]}")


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
        output(ROOT/"cases.csv",fixtures(),args.check)
    refs=archive()
    if args.recovery:
        output(ROOT/"recovery.csv",row_recovery.recovery("row-partial","row-partial-pack",refs,PAIRS),args.check)
    print("validated",len(refs),"lookup cases")
