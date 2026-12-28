"""Cross repeated trials by input, comparator, phase and width."""
from collections import Counter, defaultdict
from csv import DictReader

from tern_load import RULES, show
from tern_product import ROOT, save, require


def outcome(x, y):
    if "insufficient" in (x,y):
        return "insufficient"
    if x==y:
        return x
    if {x,y}=={"faster","slower"}:
        return "opposite"
    return "mixed"


def inventory(rows):
    index={}
    for r in rows:
        key=tuple(r[f] for f in ("case","n","phase","method","reference"))
        require(key not in index,"duplicate contrast")
        index[key]=r
    return index


def summary(first, second):
    require(set(first)==set(second),"changed series coverage")
    groups=defaultdict(list)
    for key,a in first.items():
        b=second[key]
        for rule in RULES:
            for r in (a,b):
                require(bool(r[rule])==(r[rule+"_result"]!="insufficient"),"missing contrast")
            groups[key[1:]+(rule,)].append((a,b))
    out=[]
    for (n,phase,method,ref,rule),rows in sorted(groups.items()):
        results = [outcome(a[rule+"_result"],b[rule+"_result"]) for a,b in rows]
        counts = Counter(results)
        common = [(a,b) for a,b in rows if a[rule] and b[rule]]
        cell=dict(phase=phase,n=n,method=method,reference=ref,filter=rule,cases=len(rows),common=len(common))
        for j in range(2):
            cell[f"all{j+1}"]=show([float(pair[j]["raw"]) for pair in rows])
            cell[f"same{j+1}"]=show([float(pair[j]["raw"]) for pair in common])
            cell[f"clean{j+1}"]=show([float(pair[j][rule]) for pair in common])
        for tag in ("faster","slower","held","mixed","opposite","insufficient"):
            cell[tag]=counts[tag]
        cell["wins"]=" ".join(a["case"] for (a,b),tag in zip(rows,results,strict=True) if tag=="faster")
        cell["reversed"]=" ".join(a["case"] for (a,b),tag in zip(rows,results,strict=True) if tag=="opposite")
        out.append(cell)
    return out


def report(suite,check):
    path=ROOT/"rerun"/suite
    def load(src):
        with (src/"stability.csv").open() as f:
            return inventory(DictReader(f))
    rows=summary(load(ROOT/suite),load(path))
    save(path/"repeated.csv",rows,check)
    print(suite,len(rows),"repeated contrasts")


if __name__=="__main__":
    import argparse
    cli=argparse.ArgumentParser(description=__doc__)
    cli.add_argument("--check",action="store_true")
    args=cli.parse_args()
    for suite in ("carry","carrylong"):
        report(suite,args.check)
