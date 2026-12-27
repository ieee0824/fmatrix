"""Verify joint mixed-radix assignment, scratch, and residual costs."""
from argparse import ArgumentParser
from collections import Counter
import os
from pathlib import Path
import subprocess
from tempfile import TemporaryDirectory

from armprobe.report import require
from exploration.rivals.seventeenth.modes.radix_oracle import solve
import factor_inputs
import row_axis as axis
import row_compact
import row_digits as digits
import row_match
from row_order import output
import row_recovery

ROOT = axis.ROOT.parent/"radix"
CONTROLS = ("dense", "direct-or-csr", "lut4", "lut8", "expand", "split", "mix", "work", "axis", "axis-work")
MODES = ("radix", "radix-work")
NAMES = CONTROLS+("axis-fast",)+MODES+("radix-plain","radix-go")
PAIRS = [(b,a) if (a,b) in (("radix-plain","radix"), ("radix-go","radix"), ("radix-go","radix-plain"))
         else (a,b) for i,a in enumerate(NAMES) for b in NAMES[:i]]
PRIMARY = " ".join([a+"/"+b for a in MODES for b in CONTROLS]+
                   ["radix-work/radix","axis-fast/axis","radix/axis-fast","radix-plain/axis",
                    "radix/radix-plain","radix-plain/radix-go"])


def generate():
    profiles, checks = [], []
    for name, src in axis.archive(True).items():
        r = dict(src)
        m,k,d,lo = (int(r[x]) for x in ("m", "k", "degree", "minimum"))
        raw = (row_match.FIXTURES/(name+".pmm1")).read_bytes()
        factor_inputs.check(raw,r)
        sols = solve(raw[64:64+m*k], m, k)
        print("oracle", len(profiles)+1, name, flush=True)
        left, work = (m*d,0) if d == lo else (m*((k+7)//8), 2048*((k+7)//8))
        for i,(mode,sol) in enumerate(zip(MODES, (sols[3],sols[11]), strict=True),1):
            score,err,q = sol or (-1,0,0)
            chosen = sol is not None and score < left+work
            scratch = 8*(q+m//q) if q else 0
            total = score-8*(i-1)*err
            record = dict(encoded=int(chosen), left=total-scratch if chosen else left+1,
                          work=scratch if chosen else work, corrected=err if chosen else 0, span=q if chosen else 0,
                          score=score,proposal=total,proposal_writes=err,proposal_span=q)
            reference = int(r[("axis" if i == 1 else "axis-work")+"_score"])
            require((score == -1) == (reference == -1) and score <= reference+4, "two-digit ceiling")
            r.update({mode+"_"+key: v for key,v in record.items()})
            checks.append(dict(case=name,m=m,k=k,mode=i,
                               **{key: record[key] for key in ("encoded","left","work","corrected","span")}))
        require(r["radix_proposal"] <= r["radix-work_proposal"], "unexpected storage order")
        require(r["radix_proposal_writes"] >= r["radix-work_proposal_writes"], "unexpected error order")
        profiles.append(r)
    return profiles,checks


def archive(write=False):
    rows = row_compact.read(ROOT/"profiles.csv")
    refs = {r["case"]: r for r in rows}
    base = axis.archive(write)
    require(len(rows)==len(refs)==64 and list(refs)==list(base), "radix roster")
    for name,orig in base.items():
        require(all(refs[name][key]==v for key,v in orig.items()), "changed original axis profile")
    return refs


def costs(r):
    values = axis.costs(r)
    out = {label:values[label] for label in CONTROLS}
    out["axis-fast"] = values["axis"]
    for label in MODES:
        out[label] = int(r[label+"_left"]),int(r[label+"_work"])
    out["radix-plain"] = out["radix-go"] = out["radix"]
    return out


def check_plans(refs,actual,setup=False):
    require(refs.keys()==actual.keys() and len(actual)==64,"radix plans")
    for name,r in refs.items():
        expected = {("setup-" if setup else "")+x:v for x,v in costs(r).items()}
        require(actual[name]==expected, f"{name}: {actual[name]} != {expected}")


def cap(method, r):
    label = method.removeprefix("setup-")
    if label.startswith("radix"):
        m = int(r["m"])
        return max(1, min(2048, (24 << 20)//(96*m+(512 << 10))))
    return digits.cap(method,r)


class Pack:
    NAMES = tuple("setup-"+label for label in NAMES)
    PAIRS = [("setup-"+x,"setup-"+y) for x,y in PAIRS]

    @staticmethod
    def check_plans(refs,actual):
        check_plans(refs,actual,True)


def verify_plans(profiles, check):
    with TemporaryDirectory() as folder:
        stats = Path(folder)/"radices.csv"
        env = dict(os.environ, FMATRIX_RADIX_INPUTS=str(row_match.FIXTURES.resolve()),
                   FMATRIX_RADIX_ORACLE=str((ROOT/"oracle.csv").resolve()), FMATRIX_RADIX_STATS=str(stats))
        subprocess.run(["go","test","-v","-count=1","-run","^TestRadixOracle$","./internal/indexpanel"],
                       env=env,cwd=Path(__file__).resolve().parents[1],check=True)
        rows = row_compact.read(stats)
        choices = {(r["case"], int(r["mode"])): r["radices"] for r in rows}
        require(len(choices) == len(rows) == 128, "radix assignment count")
        for r in profiles:
            for i, mode in enumerate(MODES, 1):
                z = choices[r["case"], i]
                q = int(r[mode+"_span"])
                require((z == "-") == (q == 0), "missing split")
                if q:
                    u, path = 1,[]
                    for d in z.split("x"):
                        require(int(d)>=2, "unit radix")
                        u *= int(d)
                        path.append(u)
                    require(int(r["m"]) == u and q in path[:-1], "incomplete path")
                r[mode+"_radices"] = z
        output(ROOT/"profiles.csv", profiles, check)


if __name__=="__main__":
    ap = ArgumentParser(description=__doc__)
    ap.add_argument("--prepare",action="store_true")
    ap.add_argument("--check",action="store_true")
    args = ap.parse_args()
    if args.prepare:
        profiles,checks = generate()
        output(ROOT/"oracle.csv",checks,args.check)
        verify_plans(profiles,args.check)
        for mode in MODES:
            print(mode,Counter(r["suite"] for r in profiles if r[mode+"_encoded"]))
    else:
        output(ROOT/"recovery.csv",row_recovery.recovery("row-radix","row-radix-pack",archive(),PAIRS),args.check)
