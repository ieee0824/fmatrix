"""Hold predictors fixed while moving both temporary tables inside the destination."""
from argparse import ArgumentParser
from collections import Counter
import os
import subprocess

from armprobe.report import require
import row_compact
import row_match
from row_order import output
import row_ragged
import row_recovery
import row_tail

BASE = row_tail.BASE
ROOT = row_tail.ROOT/"inside"
CONTROLS = ("dense","direct-or-csr","lut8","ragged","tail")
MODES = ("left-r","left-t","left-any")
NAMES = CONTROLS + ("inside-r","inside-t","wide-r","stream-r","quick-r","quick-t") + MODES
PAIRS = [(a,b) for i,a in enumerate(NAMES) for b in NAMES[:i]]
PRIMARY = ("inside-r/ragged inside-t/tail wide-r/inside-r stream-r/inside-r "
           "quick-r/stream-r quick-r/wide-r quick-r/inside-r quick-t/inside-t "
           "left-r/quick-r left-t/quick-t left-any/left-r left-any/left-t " +
           " ".join(a+"/"+b for a in ("quick-r","quick-t","left-any") for b in CONTROLS))


def predictor(name):
    if name in CONTROLS or name in MODES:
        return name
    return "tail" if name.endswith("-t") else "ragged"


def record(r, label, proposal, digits):
    m,k,d,low = map(int, (r["m"],r["k"],r["degree"],r["minimum"]))
    left,work = (m*d,0) if d==low else (m*((k+7)//8),2048*((k+7)//8))
    score,errors,q = proposal
    use = score < left+work
    item = dict(encoded=int(use), left=score if use else left+1, work=0 if use else work,
                corrected=errors if use else 0, span=q if use else 0, digits=int(use and digits),
                score=score, proposal_writes=errors, proposal_span=q)
    r.update({label+"_"+key:v for key,v in item.items()})


def generate():
    refs = row_tail.archive(True)
    request = []
    for key, r in refs.items():
        path = (row_match.FIXTURES/(key+".pmm1")).relative_to(BASE)
        m,q = int(r["m"]),int(r["ragged_proposal_span"])
        ceiling = int(r["ragged_score"])-8*(q+(m+q-1)//q)+4
        request.append(" ".join(map(str, (path,m,r["k"],ceiling,ceiling))))
    proc = subprocess.run(["go","run","./tools/exploration/rivals/seventeenth/tailcheck","--inside"],
                          text=True,cwd=BASE,input="\n".join(request)+"\n",
                          check=True,stdout=subprocess.PIPE)
    result = []
    for (key,raw), line in zip(refs.items(),proc.stdout.splitlines(),strict=True):
        r = dict(raw)
        paths,candidates,*prices = map(int,line.split())
        require(0<candidates<=paths==int(r["paths"]) and len(prices)==6,"inside path count")
        t,a = prices[:3],prices[3:]
        require(t<=a,"lost a two-digit solution")
        a[0]-=4
        for label,p in (("ragged",a),("tail",t)):
            m,q=int(r["m"]),int(r[label+"_proposal_span"])
            require(p[0]<=int(r[label+"_score"])-8*(q+(m+q-1)//q),"resident ceiling")
        use_digits=t[:2]<a[:2]
        record(r,"left-r",a,False)
        record(r,"left-t",t,True)
        record(r,"left-any",t if use_digits else a,use_digits)
        r["inside_candidates"]=candidates
        print(key,paths,candidates,a,t,flush=True)
        result.append(r)
    return result


def archive(write=False):
    old = row_tail.archive(write)
    rows = row_compact.read(ROOT/"profiles.csv")
    refs = {r["case"]:r for r in rows}
    require(len(rows)==len(refs)==40 and list(refs)==list(old),"inside roster")
    for key,r in old.items():
        require(all(refs[key][k]==v for k,v in r.items()),"inside source mismatch")
    return refs


def costs(r):
    base = row_tail.costs(r)
    values = {x:base[x] for x in CONTROLS}
    for name in NAMES[len(CONTROLS):]:
        label = predictor(name)
        values[name] = int(r[label+"_left"]), 0 if int(r[label+"_encoded"]) else int(r[label+"_work"])
    return values


def check_plans(refs,actual,setup=False):
    require(refs.keys()==actual.keys() and len(actual)==40,"inside plans")
    for name,r in refs.items():
        expected={("setup-" if setup else "")+x:v for x,v in costs(r).items()}
        require(expected==actual[name],f"{name}: {actual[name]} != {expected}")


def cap(method,r):
    name = method.removeprefix("setup-")
    return row_tail.cap("tail" if name in MODES else predictor(name),r)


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
        rows=generate()
        output(ROOT/"profiles.csv",rows,args.check)
        subprocess.run(["go","test","-count=1","-v","-run","^TestInsideOracle$","./internal/indexpanel"],
                       check=True,cwd=BASE,env=dict(os.environ,FMATRIX_TAIL_ROOT=str(BASE)))
        for name in MODES:
            print(name,Counter((r[name+"_encoded"],r[name+"_digits"]) for r in rows))
    else:
        output(ROOT/"recovery.csv",row_recovery.recovery("row-inside","row-inside-pack",archive(),PAIRS),
               args.check)
