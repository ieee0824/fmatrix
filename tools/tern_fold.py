"""Cross allocation slots, output offsets and identical-closure controls."""
import argparse
from collections import Counter, defaultdict
import csv
from datetime import datetime
import gzip
from statistics import median

from single import collect, probes
from tern_load import compare, combine
from tern_product import ROOT, CLOCKS, flag, require, elapsed, save

# The first group touches only the initial panel, the second has the
# same three panels as the placement study. A third varies inner length.
PAIRS = 12
FOLDER = ROOT/"fold"
ROSTER = [(band,m,k) for m in (2032,2040,2048,2056) for band,k in (("edges",384),("first",128))]
ROSTER += [("extend",m,k) for k in (256,384,1024,4096) for m in (23,80,509,2040,4096)]


def layout(band):
    left = (0,) if band=="extend" else (0,64,8192)
    shifts = (0,) if band=="extend" else (0,16320)
    methods = {"alias":(0,-1,0)}
    for a in left:
        for d in shifts:
            methods[f"f{a}_d{d}"]=(a,-1,d)
            if band=="first":
                continue
            for w in shifts:
                for v in "sv":
                    methods[f"{v}{a}_d{d}_w{w}"]=(a,w,d)
    return methods


def contrasts(band):
    yield "alias","f0_d0"
    for method,(a,w,d) in layout(band).items():
        if method=="alias":
            continue
        mode=method[0]
        if mode in "sv":
            yield f"f{a}_d{d}",method
            if mode=="s":
                yield f"v{a}_d{d}_w{w}",method
        if w>0 or d>0:
            yield method,f"{mode}{a}_d0"+("" if mode=="f" else "_w0")
        if a>0 and w<=0 and d==0:
            yield method,f"{mode}0_d0"+("" if mode=="f" else "_w0")


def geometry(r,series,digests):
    band,m,k=r["band"],int(r["m"]),int(r["k"])
    name=(band,m,k)
    require(name in ROSTER and r["case"]==f"{band}-{m}x{k}x2","shape")
    count=max(1,min(4096,(48*2040*384)//(m*k)))
    i=ROSTER.index(name)
    expected=layout(band)
    require(r["method"] in expected,"invalid method")
    loc=tuple(int(r[field]) for field in ("left_mod","tmp_mod","dst_mod"))
    require(loc==expected[r["method"]],"altered offsets")
    fields=("n","seed","order_seed","series","per_rep","reps","left_B","work_B","order")
    require(tuple(int(r[f]) for f in fields)==(2,2026122807,971*series+i,series,4*count,1,m*k//4,
                0 if loc[1]<0 else 8*m,series%2),"work or repetitions")
    require(r["phase"]=="mul" and len(bytes.fromhex(r["sha256"]))==32 and
            digests.setdefault((m,k),r["sha256"])==r["sha256"],"operands changed")


def verify(rows, series, digests, pairs=PAIRS):
    rates=sorted(x for r in rows for x in probes(r))
    ref=rates[len(rates)//5]
    stamps=[]
    for r in rows:
        geometry(r,series,digests)
        require(all(int(r[k])>0 for k in CLOCKS),"missing clock")
        stamps.append(datetime.fromisoformat(r["start"].replace("Z","+00:00")))
        r["flags"]=flag(r,ref)
        r["flag"]=any(r["flags"])
    require(all(x<y for x,y in zip(stamps,stamps[1:])),"start order")
    groups = collect(rows)
    require(len(groups)==len(ROSTER),"missing shapes")
    for group in groups.values():
        require(len(group)==2*pairs,"pairs")
        first=group[0,0]
        require(set(first)==set(layout(first["alias"]["band"])),"missing method")
        for arm in group.values():
            for method,r in arm.items():
                require(all(r[k]==first[method][k] for k in ("left_mod","tmp_mod","dst_mod","probe_reps")),"unstable run")
    return groups, stamps[0], stamps[-1],dict(series=series,records=len(rows),flags=sum(r["flag"] for r in rows),
                                             p20_ns="%.4f"%ref,thread=sum(r["flags"][0] for r in rows),
                                             process=sum(r["flags"][1] for r in rows),probe=sum(r["flags"][2] for r in rows))


def audit(check, repeat=False):
    digests = {}
    with gzip.open(ROOT/"positions"/"mul1.csv.gz","rt") as f:
        for r in csv.DictReader(f):
            key=(int(r["m"]),int(r["k"]))
            require(digests.setdefault(key,r["sha256"])==r["sha256"],"parent changed")
    require(len(digests)==4,"missing parent")
    rec, times, runs = defaultdict(list), [], []
    prior = None
    base = FOLDER / "repeat" if repeat else FOLDER
    lo, pairs = (5, 24) if repeat else (1, PAIRS)
    if repeat:
        # Verify operand identity and temporal separation across campaigns.
        for i in range(1,5):
            with gzip.open(FOLDER/f"mul{i}.csv.gz","rt") as f:
                _, begin, end, _ = verify(list(csv.DictReader(f)),i,digests)
            require(prior is None or begin>prior,"earlier overlap")
            prior=end
        require(len(digests)==len(ROSTER)-1,"incomplete first campaign")
    sources = [base/f"mul{i}.csv.gz" for i in range(lo,lo+4)]
    require(set(base.glob("*.csv.gz"))==set(sources),"unexpected files")
    for series,src in enumerate(sources,lo):
        with gzip.open(src,"rt") as f:
            groups, start, end, log=verify(list(csv.DictReader(f)),series,digests,pairs)
        require(prior is None or start>prior,"overlap")
        prior=end
        runs.append(log)
        for key,group in groups.items():
            first=group[0,0]
            band=first["alias"]["band"]
            for method,v in sorted(first.items()):
                times.append(dict(case=key[0],series=series,method=method,
                                  left_mod=v["left_mod"],tmp_mod=v["tmp_mod"],dst_mod=v["dst_mod"],
                                  **{c:"%.4f"%median(elapsed(q[method],c) for q in group.values()) for c in CLOCKS}))
            for a,b in contrasts(band):
                rec["mul",key[0],2,a,b].append(compare(group,pairs,a,(b,)))
    detail,summary=combine(rec)
    for file,data in (("audit",runs),("times",times),("stability",detail),("filters",summary)):
        save(base/(file+".csv"),data,check)
    print(sum(r["records"] for r in runs),"intervals,",sum(r["flags"] for r in runs),"flagged")
    print(len(detail),"comparisons",Counter(r["series_result"] for r in detail))


if __name__=="__main__":
    cli=argparse.ArgumentParser(description=__doc__)
    cli.add_argument("--check",action="store_true")
    cli.add_argument("--repeat",action="store_true")
    args=cli.parse_args()
    audit(args.check,args.repeat)
