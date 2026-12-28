"""Audit matched, single-thread ternary searches without selecting a fast sample."""
from argparse import ArgumentParser
from collections import Counter,defaultdict
import csv
from fractions import Fraction
import gzip
from itertools import zip_longest
from pathlib import Path
from statistics import median

from arbor_host import KEYS, require
from row_compact import read
from row_order import output

BASE = Path(__file__).resolve().parents[1]
ROOT = BASE/"results/row-order/ternplan/host"
METHODS = ("shared","separate","unfiltered","shared2","small","pairs2","short2")
PAIRS = ("shared/separate","shared/unfiltered","small/shared2","short2/pairs2")
METRICS = ("wall","cpu")
GATE = Fraction(21,20)
ROUNDS,SERIES = 4,4


def fixtures():
    rows = [r for cohort in ("book","hold") for r in read(ROOT.parents[1]/cohort/"cases.csv")]
    require(len(rows)==len({r["case"] for r in rows})==56,"ternary roster")
    return rows


def schedule(panels,series):
    require(len(panels)==56 and 1<=series<=SERIES,"schedule shape")
    for turn in range(ROUNDS):
        for j in range(len(panels)):
            i = (11*j+5*turn+13*(series-1))%len(panels)
            r = panels[i]
            off = (i+turn+2*(series-1))%len(METHODS)
            order = METHODS[off:]+METHODS[:off]
            for d in range(2):
                rev = d^((turn+i+series)&1)
                for k,name in enumerate(order[::-1] if rev else order,1):
                    yield (series,turn+1,rev,k,r["case"],int(r["m"]),name)


def fmt(x):
    return "" if x is None else f"{float(x):.6f}"


def direction(lo,hi):
    require(lo<=hi,"interval")
    return "faster" if lo>GATE else "slower" if hi*GATE<1 else "held"


def audit(panels,series,rows):
    groups = defaultdict(list)
    platform,controls = set(),[]
    n = 0
    for row,key in zip_longest(rows,schedule(panels,series)):
        require(row and key and tuple(row[k] for k in KEYS)==tuple(map(str,key)),"unexpected trial")
        platform.add(tuple(row[k] for k in ("go","os","arch")))
        r,w,u,b,a,z = (int(row[k]) for k in ("reps","wall_ns","cpu_ns","control_before_ns",
                                             "control_after_ns","allocated_B"))
        require(1<=r<=64 and min(w,u,b,a)>0 and z>=0,"invalid observation")
        groups[key[4],key[6]].append((key[2],r,w,u,b,a,z))
        controls.extend((b,a))
        n += 1
    require(len(platform)==1 and len(groups)==len(panels)*len(METHODS),"inventory")
    base = sorted(controls)[(len(controls)-1)//5]
    scores,counts = {},Counter()
    for k,data in groups.items():
        require(len(data)==2*ROUNDS and len({x[1] for x in data})==1,"repetition count changed")
        clean,all_points,directions = [],[],[0,0]
        for rev,r,w,u,b,a,z in data:
            gap = 20*u<19*w or 20*u>21*w
            busy = 10*max(b,a)>11*base
            counts["gap"] += gap
            counts["busy"] += busy
            counts["flags"] += gap or busy
            point = (Fraction(w,r),Fraction(u,r))
            all_points.append(point)
            if not gap and not busy:
                directions[rev] += 1
                clean.append(point)
        eligible = len(clean)>=6 and min(directions)>=2
        counts["eligible"] += eligible
        def aggregate(points,fn):
            return tuple(fn(x) for x in zip(*points)) if points else (None,None)
        scores[k] = dict(ok=int(eligible),forward=directions[0],reverse=directions[1],
                         alloc=median(Fraction(x[6],x[1]) for x in data),
                         clean=aggregate(clean,median),all=aggregate(all_points,median),
                         low=aggregate(all_points,min),high=aggregate(all_points,max))
    go,system,arch = next(iter(platform))
    return dict(series=series,go=go,system=system,arch=arch,n=n,control20_ns=base,**counts),scores


def compare(panels,runs):
    require(len(runs)==SERIES,"missing series")
    costs,pairs,summary = [],[],[]
    distributions = defaultdict(list)
    for panel in panels:
        c = panel["case"]
        cohort = c.split("-")[0]
        for k in METHODS:
            for j,run in enumerate(runs,1):
                p = run[c,k]
                cost = dict(case=c,method=k,series=j,eligible=p["ok"],ok_forward=p["forward"],
                            ok_reverse=p["reverse"],allocated_B=fmt(p["alloc"]))
                for kind in ("clean","all","low","high"):
                    cost.update({kind+"_"+key+"_ns":fmt(z) for key,z in zip(METRICS,p[kind],strict=True)})
                costs.append(cost)
        for pair in PAIRS:
            x,y = pair.split("/")
            a,b = ([s[c,k] for s in runs] for k in (x,y))
            admitted = all(r["ok"] for r in a+b)
            row = dict(case=c,cohort=cohort,band=panel["band"],method=x,reference=y,eligible=int(admitted),
                       allocated_B=fmt(median(r["alloc"] for r in a)),
                       reference_B=fmt(median(r["alloc"] for r in b)))
            for mode in ("clean","all","span"):
                if mode=="clean" and not admitted:
                    lo,mid,hi,result = None,None,None,"excluded"
                elif mode=="span":
                    # Adversarially pair the slowest observed candidate
                    # with the fastest reference, separately on each clock.
                    lo = min(min(r["low"][i] for r in b)/max(r["high"][i] for r in a) for i in range(2))
                    hi = max(max(r["high"][i] for r in b)/min(r["low"][i] for r in a) for i in range(2))
                    mid,result = None,direction(lo,hi)
                else:
                    ratios = [v/u for p,q in zip(a,b,strict=True)
                              for u,v in zip(p[mode],q[mode],strict=True)]
                    lo,mid,hi = min(ratios),median(ratios),max(ratios)
                    result = direction(lo,hi)
                for group in (cohort,"both"):
                    distributions[group,pair,mode].append((result,mid))
                row.update({mode+"_low":fmt(lo),mode+"_high":fmt(hi),mode+"_result":result})
                if mode!="span":
                    row[mode+"_ratio"] = fmt(mid)
            pairs.append(row)
    for (g,pair,mode),items in distributions.items():
        labels = Counter(k for k,_ in items)
        medians = [x for _,x in items if x is not None]
        x,y = pair.split("/")
        summary.append(dict(cohort=g,method=x,reference=y,sample=mode,n=len(items),
                            median_ratio=fmt(median(medians)) if medians else "",
                            **{k:labels[k] for k in ("faster","slower","held","excluded")}))
    return dict(costs=costs,paired=pairs,summary=summary)


def main(check,collect):
    require(not check or not collect,"choose audit or collection")
    panels = fixtures()
    audit_rows,runs,originals = [],[],[]
    for series in range(1,SERIES+1):
        file = ROOT/f"run{series}.csv.gz"
        if collect:
            data = (BASE/"build"/f"tern-host-{series}.csv").read_bytes()
            originals.append((file,data))
            rows = list(csv.DictReader(data.decode("ascii").splitlines()))
        else:
            with gzip.open(file,"rt",encoding="ascii") as f:
                rows = list(csv.DictReader(f))
        r,s = audit(panels,series,rows)
        runs.append(s)
        audit_rows.append(r)
        print(r)
    require(len({(r["go"],r["system"],r["arch"]) for r in audit_rows})==1,"mixed platforms")
    reports = compare(panels,runs)
    if collect:
        ROOT.mkdir(parents=True,exist_ok=True)
        for f,b in originals:
            if f.exists():
                require(gzip.decompress(f.read_bytes())==b,"refuse to replace a measured run")
            else:
                with f.open("xb") as out:
                    out.write(gzip.compress(b,mtime=0))
    output(ROOT/"audit.csv",audit_rows,check)
    for k,rows in reports.items():
        output(ROOT/(k+".csv"),rows,check)


if __name__=="__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--check",action="store_true")
    cli.add_argument("--collect",action="store_true")
    main(**vars(cli.parse_args()))
