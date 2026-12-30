"""Exploratory strata for the repeated C54 measurements. No changes to the filters."""
import argparse
import csv
from collections import Counter, defaultdict
from statistics import median

from tern_patch_repeat import block, medians, metadata
from tern_patch_visits import BLOCKS, DEST, PHASES, specialist
from tern_payback import COUNTS, ratios
from tern_product import ROOT, patch_profile, require, save

SHAPES = ("pairfix/all8", "nine36/all8", "pairfix/nine36")
REFS = ("dense", "spec", "row8")


def read(path):
    with path.open() as f:
        return list(csv.DictReader(f))


def groups(book):
    by_shape = defaultdict(list)
    prior = {r["case"]: r for r in read(ROOT/"patch"/"stability.csv")
             if r["phase"]=="mul" and r["method"]=="pairfix" and r["reference"]=="all8"}
    for r in read(DEST/"stability.csv"):
        if r["phase"]!="mul" or r["method"]+"/"+r["reference"] not in SHAPES:
            continue
        name = r["case"]
        old = prior[name]
        p = book[name][1]
        dims = tuple(int(p[k]) for k in ("n","m","k"))
        require(r["series"] and int(r["n"])==dims[0],"coverage")
        same = r["method"]=="pairfix" and r["reference"]=="all8" and old["series"]
        by_shape[dims+(r["method"],r["reference"])].append((r,old if same else None))
    require(len(by_shape)==54 and all(len(v)==6 for v in by_shape.values()),"strata")
    for (n,m,k,a,b),rows in sorted(by_shape.items()):
        def value(col):
            return "%.6f"%median(float(row[col]) for row,_ in rows)
        counts = Counter(row["series_result"] for row,_ in rows)
        yield dict(n=n,m=m,k=k,method=a,reference=b,raw=value("raw"),clean=value("series"),
                   faster=counts["faster"],slower=counts["slower"],held=counts["held"],
                   prior_usable=sum(bool(old) for _,old in rows))


def costs(book):
    # Waive the row-major conversion exactly as in the primary comparison.
    saved = {(r["case"],int(r["uses"])):r for r in read(DEST/"reuse.csv")
             if r["reference"]=="all8" and r["free"]=="2" and r["method"]=="pairfix"}
    tables = defaultdict(lambda:defaultdict(list))
    for phase in PHASES:
        ref = metadata(phase,book)
        for ix in range(BLOCKS):
            merged,_ = block(ix,phase,book,ref)
            for case,g in sorted(merged.items()):
                p = book[case][1]
                spec = specialist(int(p["k"]),int(p["n"]))
                names = ("pairfix","dense",spec,"row8")
                scores,seen = medians(g,names,phase=="pack")
                require(seen>=2,"insufficient visits")
                tables[case][phase].append(scores["clean","wall_ns"])
            del merged,g
    for case,d in sorted(tables.items()):
        p = book[case][1]
        for uses in COUNTS:
            trials,leaders = [],Counter()
            for prep in d["pack"]:
                for mul in d["mul"]:
                    trials.append(ratios(prep,mul,uses,2))
                    costs = [a+uses*b for a,b in zip(prep[1:],mul[1:],strict=True)]
                    best = min(costs)
                    hits = [s for s,cost in zip(REFS,costs,strict=True) if cost==best]
                    leaders[hits[0] if len(hits)==1 else "tie"] += 1
            row = saved[case,uses]
            require(len(trials)==9 and "%.6f"%median(trials)==row["clean"],"reuse estimate")
            yield dict(case=case,n=p["n"],m=p["m"],k=p["k"],uses=uses,
                       clean=row["clean"],result=row["result"],
                       **{key:leaders[key] for key in (*REFS,"tie")})


if __name__=="__main__":
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--check",action="store_true")
    opt = ap.parse_args()
    roster = patch_profile()
    for name,items in (("shapes",groups(roster)),("leaders",costs(roster))):
        rows = list(items)
        save(DEST/(name+".csv"),rows,opt.check)
        print(name,len(rows),flush=True)
