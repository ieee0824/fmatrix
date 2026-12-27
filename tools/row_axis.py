"""Two coordinate tables and exact cell repairs, using the existing 64 input frames."""
from argparse import ArgumentParser
from collections import Counter
import os
from pathlib import Path
import subprocess

from armprobe.report import require
import factor_inputs
import row_compact
import row_digits as digits
import row_match
from row_order import output
import row_recovery

ROOT = digits.ROOT.parent/"axis"
CONTROLS = digits.CONTROLS+("mix","work")
MODES = ("axis","axis-work")
NAMES = CONTROLS+MODES+("axis-go",)
PAIRS = [(b, a) if a == b+"-go" else (a, b) for i, a in enumerate(NAMES) for b in NAMES[:i]]
PRIMARY = " ".join([a+"/"+b for a in MODES for b in CONTROLS]+["axis-work/axis", "axis/axis-go"])


def price(counts, g):
    # Count ones directly in each ordered slice. No inverted lists,
    # trial bound, reciprocal, early exit or pruning as in Go.
    errors = sum(min(v, g-v) for v in counts)
    cost = min(sum(2*v > g for v in counts), 1+sum(2*v < g for v in counts))
    return cost, errors


def search(x, m, k):
    columns = [x[j::k] for j in range(k)]
    solutions = {3: [], 11: []}
    for b in range(2,m):
        if m%b:
            continue
        a = m//b
        bills = {3: [4+9*(a+b), 0], 11: [4+9*(a+b), 0]}
        for col in columns:
            high = price([col.count(1,i,i+b) for i in range(0,m,b)], b)
            low = price([col[j::b].count(1) for j in range(b)], a)
            for c, bill in bills.items():
                units, err = min((r+c*e, e) for r,e in (high, low))
                bill[0] += units
                bill[1] += err
        for c,bill in bills.items():
            solutions[c].append((*bill,b))
    return [min(items) if items else None for items in solutions.values()]


def generate():
    profiles, checks = [], []
    for name, src in digits.archive(True).items():
        r = dict(src)
        m,k,d,lo = (int(r[x]) for x in ("m", "k", "degree", "minimum"))
        raw = (row_match.FIXTURES/(name+".pmm1")).read_bytes()
        factor_inputs.check(raw,r)
        sols = search(raw[64:64+m*k],m,k)
        left, work = (m*d,0) if d == lo else (m*((k+7)//8), 2048*((k+7)//8))
        for i,(mode,sol) in enumerate(zip(MODES,sols,strict=True),1):
            score,err,q = sol or (-1,0,0)
            chosen = sol is not None and score < left+work
            scratch = 8*(q+m//q) if q else 0
            total = score-8*(i-1)*err
            record = dict(encoded=int(chosen), left=total-scratch if chosen else left+1,
                          work=scratch if chosen else work, corrected=err if chosen else 0, span=q if chosen else 0,
                          score=score,proposal=total,proposal_writes=err,proposal_span=q)
            r.update({mode+"_"+key: v for key,v in record.items()})
            checks.append(dict(case=name,m=m,k=k,mode=i,
                               **{key: record[key] for key in ("encoded","left","work","corrected","span")}))
        require(r["axis_proposal"] <= r["axis-work_proposal"], "unexpected storage order")
        require(r["axis_proposal_writes"] >= r["axis-work_proposal_writes"], "unexpected error order")
        profiles.append(r)
    return profiles,checks


def archive(write=False):
    rows = row_compact.read(ROOT/"profiles.csv")
    refs = {r["case"]: r for r in rows}
    base = digits.archive(write)
    require(len(rows)==len(refs)==64 and list(refs)==list(base), "axis roster")
    for name,orig in base.items():
        require(all(refs[name][key]==v for key,v in orig.items()), "changed original digit profile")
    return refs


def costs(r):
    z = digits.costs(r)
    out = {name:z[name] for name in CONTROLS}
    for label in MODES:
        out[label] = int(r[label+"_left"]),int(r[label+"_work"])
    out["axis-go"] = out["axis"]
    return out


def check_plans(refs,actual,setup=False):
    require(refs.keys()==actual.keys() and len(actual)==64,"axis plans")
    for name,r in refs.items():
        expected = {("setup-" if setup else "")+x:v for x,v in costs(r).items()}
        require(actual[name]==expected, f"{name}: {actual[name]} != {expected}")


cap = digits.cap


class Pack:
    NAMES = tuple("setup-"+label for label in NAMES)
    PAIRS = [("setup-"+x,"setup-"+y) for x,y in PAIRS]

    @staticmethod
    def check_plans(refs,actual):
        check_plans(refs,actual,True)


if __name__=="__main__":
    ap = ArgumentParser(description=__doc__)
    ap.add_argument("--prepare",action="store_true")
    ap.add_argument("--check",action="store_true")
    ap.add_argument("--go",action="store_true")
    args = ap.parse_args()
    if args.prepare:
        profiles,checks = generate()
        output(ROOT/"profiles.csv",profiles,args.check)
        output(ROOT/"oracle.csv",checks,args.check)
        for mode in MODES:
            print(mode,Counter(r["suite"] for r in profiles if r[mode+"_encoded"]))
    if args.go:
        archive(True)
        env = dict(os.environ,FMATRIX_AXIS_INPUTS=str(row_match.FIXTURES.resolve()),
                   FMATRIX_AXIS_ORACLE=str((ROOT/"oracle.csv").resolve()))
        subprocess.run(["go","test","-v","-count=1","-run","^TestAxisOracle$","./internal/indexpanel"],
                       env=env,cwd=Path(__file__).resolve().parents[1],check=True)
    if not (args.go or args.prepare):
        output(ROOT/"recovery.csv",row_recovery.recovery("row-axis","row-axis-pack",archive(),PAIRS),args.check)
