"""Cost and correctness of rewriting exactly the same dual signed prediction."""
from argparse import ArgumentParser
import os
import subprocess
from tempfile import TemporaryDirectory
from pathlib import Path

from armprobe.report import require
import row_biaxis
import row_compact
from row_order import output

BASE = row_biaxis.BASE
ROOT = row_biaxis.ROOT/"streams"
CONTROLS = ("dense","direct-or-csr","lut8","left-r","left-any","dual-i")
LINES = ("signed","mask","atoms")
SUFFIX = ("","-words","-rows")
VARIANTS = ("load",)+tuple(a+b for b in SUFFIX for a in LINES)
NAMES = CONTROLS+VARIANTS
PRIMARY = [("load","dual-i"),("signed","load")]
PRIMARY += [(a+s,b+s) for s in SUFFIX for a,b in (("mask","signed"),("atoms","mask"))]
PRIMARY += [(x+a,x+b) for x in LINES for a,b in (("-words",""),("-rows",""),("-rows","-words"))]
PRIMARY += [(x,y) for x in VARIANTS for y in CONTROLS if (x,y) not in PRIMARY]
PAIRS = [(a,b) for i,a in enumerate(NAMES) for b in NAMES[:i]]


def archive(write=False):
    orig = row_biaxis.archive(write)
    sizes = row_compact.read(ROOT/"sizes.csv")
    hist = {r["case"]:r for r in row_compact.read(ROOT/"histogram.csv") if r["method"]=="dual-i"}
    require(len(sizes)==len(hist)==len(orig)==60,"stream roster")
    for (name,r),cost in zip(orig.items(),sizes,strict=True):
        ref=hist[name]
        for field in ("case","m","k","span","units","encoded"):
            require(cost[field]==ref[field],name+" "+field)
        require(cost["dual-i"]==ref["left"]==r["dual-i_left"],"dual price")
        require(cost["units"]==r["dual-i_corrected"] and cost["span"]==r["dual-i_span"],name+" prediction changed")
        size = int(cost["dual-i"])
        q = int(cost["span"])
        blocks = (q//4+((int(cost["m"])+q-1)//q)//4) if q else 0
        old = 3*int(ref["units"])
        words = 2*(int(ref["cells"])+int(ref["gaps127"]))
        require(size==int(cost["load"])==int(cost["signed"]),"reordered IDs")
        for s in SUFFIX:
            plain = int(cost["signed"+s])
            require(plain==int(cost["load"+s]),"indexed vs signed")
            require(plain-int(cost["mask"+s])==3*blocks,"four headers")
            require(plain-int(cost["atoms"+s])==size-int(cost["atoms"]),"same atom partition")
            saved = plain-2*blocks-int(cost["atoms"+s])
            require(0<=saved<=int(ref["refs"]) and saved%3==0,"invalid four-column atom count")
        require(size-old+words==int(cost["signed-words"]),"fixed words")
        rows = int(cost["signed-rows"])-size+old
        require(int(ref["cells"])+int(ref["rows"])<=rows<=int(ref["cells"])+4*int(ref["rows"]),"ragged row bytes")
        r["stream"]=cost
        r["patch_rows"]=int(ref["rows"])
        r["atoms_saved"]=(size-2*blocks-int(cost["atoms"]))//3
    return orig


def costs(r):
    values=row_biaxis.costs(r)
    costs={name:values[name] for name in CONTROLS}
    for name in VARIANTS:
        costs[name]=(int(r["stream"][name]),values["dual-i"][1])
    return costs


def check_plans(refs,actual,setup=False):
    require(refs.keys()==actual.keys() and len(actual)==60,"stream plans")
    for name,r in refs.items():
        want={("setup-" if setup else "")+x:v for x,v in costs(r).items() if not setup or x in VARIANTS}
        require(want==actual[name],f"{name}: {actual[name]} != {want}")


def cap(method,r):
    est = 4*int(r["dual-i_left"])+4096 if int(r["dual-i_encoded"]) else 128
    return max(1,min(2048,(24<<20)//est))


class Pack:
    NAMES=tuple("setup-"+x for x in VARIANTS)
    PAIRS=[("setup-"+a,"setup-"+b) for a,b in PAIRS if b in VARIANTS]

    @staticmethod
    def check_plans(refs,actual):
        check_plans(refs,actual,True)


def prepare(check):
    row_biaxis.archive(True)
    with TemporaryDirectory() as tmp:
        for kind,name in (("PATCH","histogram.csv"),("STREAM","sizes.csv")):
            dst=Path(tmp)/name
            cmd=["go","test","-v","-count=1","-run","^TestStream"+("PatchProfile" if kind=="PATCH" else "Archive")+"$",
                 "./internal/indexpanel"]
            subprocess.run(cmd,check=True,cwd=BASE,env=dict(os.environ,**{"FMATRIX_"+kind+"_PROFILE":str(dst)}))
            output(ROOT/name,row_compact.read(dst),check)
    refs=archive()
    print("verified",len(refs),"predictions and all packet lengths")


if __name__=="__main__":
    p=ArgumentParser(description=__doc__)
    p.add_argument("--prepare",action="store_true")
    p.add_argument("--check",action="store_true")
    args=p.parse_args()
    if args.prepare:
        prepare(args.check)
    else:
        archive()
