"""Audit per-matrix planning time on a single Mac thread before combining clocks."""
from argparse import ArgumentParser
from collections import Counter, defaultdict
from itertools import zip_longest
from pathlib import Path
from statistics import median

from armprobe.report import require
from row_compact import read
from row_order import output

BASE = Path(__file__).resolve().parents[1]/"results/row-order/arbor"
METHODS = ("tree","positive","center","hybrid","all")
SPROUT = ("center","sized","quick","extend","combined","joined")
KEYS = ("series","round","reverse","order","case","m","method")


def order(cases,series,methods=METHODS):
    require(len(cases)==42 and methods in (METHODS,SPROUT),"input roster")
    n = len(methods)
    for turn in range(4):
        for j in range(42):
            i = (11*j+5*turn+13*(series-1))%42
            r = cases[i]
            for direction in range(2):
                rev = direction^((turn+i+series)&1)
                for k in range(n):
                    method = methods[((n-1-k if rev else k)+i+turn+2*(series-1))%n]
                    yield (series,turn+1,rev,k+1,r["case"],int(r["m"]),method)


def decimal(n):
    return "" if n is None else f"{n:.3f}"


def audit(cases,rows,series,methods=METHODS):
    data = defaultdict(list)
    controls = []
    platform = set()
    # ExtendSized validates A without allocating the incidence matrix
    # if the original dictionary has fewer than 127 pairs.
    stack_only = set()
    if methods==SPROUT:
        extra = read(BASE.parent/"pairs512/extra.csv")
        for old,x in zip(cases,extra,strict=True):
            require(x["case"]=="pairs512-"+old["source"],"wrong extension reference")
            if int(x["base"])<127:
                require(int(x["count"])==0 and not x["hex"],"unexpected extension")
                stack_only.add(old["case"])
    for record,key in zip_longest(rows,order(cases,series,methods)):
        require(record and key and tuple(record[k] for k in KEYS)==tuple(map(str,key)),"schedule mismatch")
        platform.add(tuple(record[k] for k in ("go","os","arch")))
        fields = ("reps","wall_ns","cpu_ns","control_before_ns","control_after_ns","allocated_B")
        reps,w,c,u,v,z = (int(record[k]) for k in fields)
        require(1<=reps<=64 and min(w,c,u,v)>0 and
                (z>0 or z==0 and key[6]=="extend" and key[4] in stack_only),"invalid reading")
        data[key[4],key[6]].append((key[2],reps,w,c,u,v,z))
        controls.extend((u,v))
    require(len(platform)==1 and len(data)==42*len(methods),"host or inventory")
    base = sorted(controls)[(len(controls)-1)//5]
    flags = Counter()
    scores = {}
    for item,sample in data.items():
        require(len(sample)==8 and len({t[1] for t in sample})==1,"trials")
        clean = []
        for rev,reps,w,c,u,v,z in sample:
            gap = 20*c<19*w or 20*c>21*w
            busy = 10*max(u,v)>11*base
            flags["gap"] += gap
            flags["busy"] += busy
            flags["held"] += gap or busy
            if not (gap or busy):
                clean.append((rev,w/reps,c/reps))
        left = sum(v[0]==0 for v in clean)
        right = len(clean)-left
        cpu = median(v[2] for v in clean) if clean else None
        typical = median(v[1] for v in clean) if clean else None
        eligible = len(clean)>=6 and min(left,right)>=2
        scores[item] = dict(wall_all_ns=decimal(median(t[2]/t[1] for t in sample)),
                            wall_ns=decimal(typical),cpu_ns=decimal(cpu),allocated_B=decimal(median(t[6]/t[1] for t in sample)),
                            ok_forward=left,ok_reverse=right,eligible=int(eligible))
    go,system,arch = next(iter(platform))
    return dict(series=series,go=go,system=system,arch=arch,samples=len(rows),control20_ns=base,
                gap=flags["gap"],busy=flags["busy"],flagged=flags["held"],
                eligible=sum(s["eligible"] for s in scores.values())),scores


def paired(cases,one,two,methods=METHODS):
    rows = []
    for r in cases:
        for method in methods:
            item = r["case"],method
            a,b = one[item],two[item]
            ready = a["eligible"] and b["eligible"]
            if ready:
                x,y = float(a["wall_ns"]),float(b["wall_ns"])
                ready = 9*y<=10*x<=11*y
            rows.append(dict(case=item[0],band=r["band"],method=item[1],
                             **{k+"1":v for k,v in a.items()},**{k+"2":v for k,v in b.items()},
                             accepted=int(ready),representative_ns=decimal((x+y)/2 if ready else None)))
    return rows


def combine(pairs):
    """Use every eligible pair, rejecting disagreement across repeats."""
    require(1<=len(pairs)<=3,"pair count")
    result = []
    for group in zip(*pairs,strict=True):
        key = {k:group[0][k] for k in ("case","band","method")}
        require(all(all(r[k]==v for k,v in key.items()) for r in group),"pair order")
        observations = [float(r["representative_ns"]) for r in group if int(r["accepted"])]
        reason = "missing" if not observations else (
            "drift" if 10*max(observations)>11*min(observations) else "ok")
        result.append(dict(**key,valid_pairs=len(observations),status=reason,
                           low_ns=decimal(min(observations,default=None)),
                           high_ns=decimal(max(observations,default=None)),
                           representative_ns=decimal(median(observations) if reason=="ok" else None)))
    return result


def main(args):
    methods = SPROUT if args.sprout else METHODS
    root = args.root or (BASE.parent/"sprout/host" if args.sprout else BASE/"host")
    cases = read(BASE/"cases.csv")
    audits,sets = [],[]
    for series in range(1,args.series+1):
        stats,rows = audit(cases,read(root/f"run{series}.csv"),series,methods)
        print(stats)
        audits.append(stats)
        sets.append(rows)
    require(len({(v["go"],v["system"],v["arch"]) for v in audits})==1,"changed platform")
    output(root/"audit.csv",audits,args.check)
    pairs = []
    for j in range(0,args.series,2):
        summary = paired(cases,sets[j],sets[j+1],methods)
        print("pair",j//2+1,"accepted",sum(r["accepted"] for r in summary),len(summary))
        output(root/f"pair{j//2+1}.csv",summary,args.check)
        pairs.append(summary)
    totals = combine(pairs)
    output(root/"costs.csv",totals,args.check)
    print("combined",Counter(r["status"] for r in totals))


if __name__=="__main__":
    p = ArgumentParser(description=__doc__)
    p.add_argument("--root",type=Path)
    p.add_argument("--sprout",action="store_true")
    p.add_argument("--series",type=int,choices=(2,4,6),default=2)
    p.add_argument("--check",action="store_true")
    main(p.parse_args())
