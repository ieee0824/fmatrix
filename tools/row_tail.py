"""Exact one-digit predictors on short final rows of a mixed-radix product."""
from argparse import ArgumentParser
from collections import Counter
import os
from pathlib import Path
import subprocess

from armprobe.report import require
import row_compact
import row_match
from row_order import output
import row_ragged
import row_recovery

ROOT = row_ragged.ROOT.parent / "tail"
CONTROLS = ("dense", "direct-or-csr", "lut4", "lut8", "axis-fast",
            "radix", "radix-work", "ragged", "ragged-work")
MODES = ("tail", "tail-work")
NAMES = CONTROLS + MODES + ("tail-go",)
PAIRS = [(b, a) if (a,b) == ("tail-go","tail") else (a,b)
         for i,a in enumerate(NAMES) for b in NAMES[:i]]
PRIMARY = " ".join([a+"/"+b for a in MODES for b in CONTROLS] +
                   ["tail-work/tail", "tail/tail-go"])
BASE = Path(__file__).resolve().parents[1]


def generate():
    refs = row_ragged.archive(True)
    request = []
    for key, r in refs.items():
        path = (row_match.FIXTURES/(key+".pmm1")).relative_to(BASE)
        ceilings = [int(r[a+"_score"])+4 for a in row_ragged.MODES]
        request.append(" ".join(map(str, (path, r["m"], r["k"], *ceilings))))
    result = []
    proc = subprocess.run(["go", "run", "./tools/exploration/rivals/seventeenth/tailcheck"],
                          text=True, cwd=BASE, input="\n".join(request)+"\n",
                          check=True, stdout=subprocess.PIPE)
    for (key,raw), line in zip(refs.items(), proc.stdout.splitlines(), strict=True):
        r = dict(raw)
        paths, candidates, *prices = map(int, line.split())
        require(0 < candidates <= paths and len(prices) == 6, "path count")
        r.update(paths=paths, candidates=candidates)
        for i, suffix in enumerate(("", "-work")):
            sol = prices[3*i:3*i+3]
            for method in ("radix", "ragged"):
                prefix = method+suffix
                if int(r[prefix+"_score"]) >= 0:
                    bound = [int(r[prefix+"_score"])+4*(method=="ragged"),
                             int(r[prefix+"_proposal_writes"]), int(r[prefix+"_proposal_span"])]
                    require(sol <= bound, f"{key} lost {prefix}")
            row_ragged.record(r, "tail"+suffix, sol, 3+8*i)
        require(r["tail_proposal"] <= r["tail-work_proposal"] and
                r["tail_proposal_writes"] >= r["tail-work_proposal_writes"], "unit price")
        print("checked", key, paths, candidates, prices, flush=True)
        result.append(r)
    return result


def archive(write=False):
    old = row_ragged.archive(write)
    rows = row_compact.read(ROOT/"profiles.csv")
    refs = {r["case"]:r for r in rows}
    require(len(rows) == len(refs) == 40 and list(refs)==list(old), "tail roster")
    for name,r in old.items():
        require(all(refs[name][k] == v for k,v in r.items()), "tail base mismatch")
    return refs


def costs(r):
    base = row_ragged.costs(r)
    values = {k:base[k] for k in CONTROLS}
    for name in NAMES[len(CONTROLS):]:
        label = name.removesuffix("-go")
        values[name] = int(r[label+"_left"]), int(r[label+"_work"])
    return values


def check_plans(refs, actual, setup=False):
    require(refs.keys()==actual.keys() and len(actual)==40, "tail plans")
    for name,r in refs.items():
        expected = {("setup-" if setup else "")+x:v for x,v in costs(r).items()}
        require(actual[name]==expected, f"{name}: {actual[name]} != {expected}")


def cap(method,r):
    name = method.removeprefix("setup-")
    if name.startswith("tail"):
        return max(1,min(2048,(24<<20)//(256*int(r["m"])+(1<<20))))
    return row_ragged.cap(name,r)


class Pack:
    NAMES = tuple("setup-"+x for x in NAMES)
    PAIRS = [("setup-"+a,"setup-"+b) for a,b in PAIRS]

    @staticmethod
    def check_plans(refs,actual):
        check_plans(refs,actual,True)


if __name__ == "__main__":
    ap = ArgumentParser(description=__doc__)
    ap.add_argument("--prepare", action="store_true")
    ap.add_argument("--check", action="store_true")
    args = ap.parse_args()
    if args.prepare:
        profiles = generate()
        output(ROOT/"profiles.csv", profiles, args.check)
        env = dict(os.environ, FMATRIX_TAIL_ROOT=str(BASE))
        subprocess.run(["go","test","-count=1","-v","-run","^TestTailOracle$","./internal/indexpanel"],
                       check=True, cwd=BASE, env=env)
        plans = row_compact.read(BASE/"build/tail-paths.csv")
        require(len(plans)==80, "actual paths")
        output(ROOT/"paths.csv", plans, args.check)
        for mode in ("radix","ragged",*MODES):
            print(mode,Counter(r["suite"] for r in profiles if int(r[mode+"_encoded"])))
    else:
        output(ROOT/"recovery.csv",row_recovery.recovery("row-tail","row-tail-pack",archive(),PAIRS),
               args.check)
