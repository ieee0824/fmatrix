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

SIZES = (2032,2040,2048,2056)
OFFSETS = (64,128,256,512,2048,4096,8192,16320)
PAIRS = 12
FOLDER = ROOT/"positions"


def names(group):
    if group == "swap":
        return {f"p{p}w{w}d{d}" for p in range(2) for w in range(2)
                for d in range(2)} | {"alias"}
    require(group == "stride", "unknown group")
    return {"aligned","alias"} | {t+str(k) for t in ("d","w") for k in OFFSETS}


def swaps(name, flipped):
    if name == "alias":
        name = "p0w0d0"
    return tuple(int(x) ^ int(flipped) for x in name[1::2])


def contrasts(group,first):
    # Canonical physical order is the allocation slot (0=first).
    if group=="stride":
        for a in sorted(set(first)-{"aligned"}):
            yield a,"aligned",a,"aligned"
        return
    flipped = first["alias"]["order"]=="0"
    labels = {swaps(n,flipped): n for n in first if n!="alias"}
    yield "alias","same","alias","p0w0d0"
    yield "opposite","first",labels[1,1,1],labels[0,0,0]
    yield "logical1","logical0","p1w1d1","p0w0d0"
    for i,factor in enumerate(("left","work","output")):
        for z in sorted(labels):
            if z[i]==0:
                y=list(z)
                y[i]=1
                other="".join(str(v) for j,v in enumerate(z) if j!=i)
                yield factor+"1_"+other,factor+"0_"+other,labels[tuple(y)],labels[z]


def placement(first, band, series):
    require(set(first)==names(band), "unexpected methods")
    flipped = not series%2
    locations = {}
    for name,r in first.items():
        slot,tmp,dst = [int(r[f]) for f in ("plan_slot","tmp_mod","dst_mod")]
        require(0<=tmp<16384 and 0<=dst<16384 and tmp%4==dst%4==0,"page offset")
        if band=="swap":
            a,b,c = swaps(name,flipped)
            require(slot==a,"left slot")
            for key,v in ((("w",b),tmp),(("d",c),dst)):
                require(locations.setdefault(key,v)==v,"changed region")
        else:
            w = int(name[1:]) if name.startswith("w") else 0
            d = int(name[1:]) if name.startswith("d") else 0
            require((slot,tmp,dst)==(0,w,d),"displacement")


def verify(rows, series, digests):
    rates=sorted(x for r in rows for x in probes(r))
    ref=rates[len(rates)//5]
    stamps=[]
    for r in rows:
        m=int(r["m"])
        family=r["band"]
        require(family in ("swap","stride") and m in SIZES and r["case"]==f"{family}-{m}x384x2","identity")
        index=SIZES.index(m)*2+(family=="stride")
        require(tuple(int(r[k]) for k in ("k","n","series","seed","order_seed","per_rep","reps","left_B","work_B","order"))==
                (384,2,series,2026122807,971*series+index,192,1,96*m,8*m,series%2),"measurement unit")
        require(r["phase"]=="mul" and len(bytes.fromhex(r["sha256"]))==32 and
                digests.setdefault(m,r["sha256"])==r["sha256"],"operands changed")
        require(all(int(r[k])>0 for k in CLOCKS),"missing clock")
        stamps.append(datetime.fromisoformat(r["start"].replace("Z","+00:00")))
        r["flags"]=flag(r,ref)
        r["flag"]=any(r["flags"])
    require(all(x<y for x,y in zip(stamps,stamps[1:])),"start order")
    groups = collect(rows)
    require(len(groups)==2*len(SIZES),"missing shapes")
    for group in groups.values():
        require(len(group)==2*PAIRS,"pairs")
        first=group[0,0]
        placement(first,first["alias"]["band"],series)
        for arm in group.values():
            for method,r in arm.items():
                require(all(r[k]==first[method][k] for k in ("plan_slot","tmp_mod","dst_mod","probe_reps")),"unstable run")
    return groups, stamps[0], stamps[-1],dict(series=series,records=len(rows),flags=sum(r["flag"] for r in rows),
                                             p20_ns="%.4f"%ref,thread=sum(r["flags"][0] for r in rows),
                                             process=sum(r["flags"][1] for r in rows),probe=sum(r["flags"][2] for r in rows))


def audit(check):
    # Preserve the previously timed 2040 x 384 x 2 input exactly.
    with gzip.open(ROOT/"carrylong"/"mul1.csv.gz","rt") as f:
        sha = {r["sha256"] for r in csv.DictReader(f) if r["case"]=="carrylong-2040x384x2"}
    require(len(sha)==1,"parent input")
    digests = {2040:sha.pop()}
    rec, times, runs = defaultdict(list), [], []
    prior = None
    sources = [FOLDER/f"mul{i}.csv.gz" for i in range(1,5)]
    require(set(FOLDER.glob("*.csv.gz"))==set(sources),"unexpected files")
    for series,src in enumerate(sources,1):
        with gzip.open(src,"rt") as f:
            groups, start, end, log=verify(list(csv.DictReader(f)),series,digests)
        require(prior is None or start>prior,"overlap")
        prior=end
        runs.append(log)
        for key,group in groups.items():
            first=group[0,0]
            band=first["alias"]["band"]
            for method,v in sorted(first.items()):
                times.append(dict(case=key[0],series=series,method=method,
                                  plan_slot=v["plan_slot"],tmp_mod=v["tmp_mod"],dst_mod=v["dst_mod"],
                                  **{c:"%.4f"%median(elapsed(q[method],c) for q in group.values()) for c in CLOCKS}))
            for method,ref,a,b in contrasts(band,first):
                rec["mul",key[0],2,method,ref].append(compare(group,PAIRS,a,(b,)))
    detail,summary=combine(rec)
    for file,data in (("audit",runs),("times",times),("stability",detail),("filters",summary)):
        save(FOLDER/(file+".csv"),data,check)
    print(sum(r["records"] for r in runs),"intervals,",sum(r["flags"] for r in runs),"flagged")
    print(len(detail),"comparisons",Counter(r["series_result"] for r in detail))


if __name__=="__main__":
    cli=argparse.ArgumentParser(description=__doc__)
    cli.add_argument("--check",action="store_true")
    audit(cli.parse_args().check)
