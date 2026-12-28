"""Re-measure one fresh left conversion followed immediately by N products."""
import argparse
import csv
import gzip
from collections import Counter, defaultdict
from datetime import datetime
from statistics import median

from single import collect, probes
from tern_load import compare, combine
from tern_payback import estimates, ROW_ONLY
from tern_product import CLOCKS, ROOT, elapsed, flag, require, save
from tern_series import classify

SCHEDULE = {
    (128,2):(1,4,8,12,14,15,16,24,32,40,43,44,48,64,128),
    (1024,2):(1,4,8,16,24,32,64,128,256),
    (12288,2):(4,8,10,11,12,16,32,64,128,256,305,306,384,512),
    (65408,2):(4,6,7,8,16,32,64,128),
    **{(k,1):(1,8,16,32,64,128) for k in (128,1024,12288,65408)}
}
ROSTER = {f"burst-240x{k}x{n}-u{u}":(k,n,u) for (k,n),us in SCHEDULE.items() for u in us}
SEED=2026122807
PAIRS=10


def methods(k,n):
    specialist="tile8" if n==2 else "pinned" if k==128 else "vec8"
    return "b48" if n==2 else "s30",("dense",specialist,"row8")


def window_kind(record,count):
    if record["kind"]=="insufficient":
        return "unavailable"
    if record["kind"]=="empty":
        return "never"
    if count<int(record["start"]):
        return "before"
    if record["end"] and count>int(record["end"]):
        return "after"
    return "inside"


def audit(rows,i,src):
    groups=collect(rows)
    require(len(groups)==len(ROSTER)==70 and {key[0] for key in groups}==set(ROSTER),"shape roster")
    control=sorted(p for r in rows for p in probes(r))
    ref=control[len(control)//5]
    stamps=[]
    for r in rows:
        require(r["phase"]=="mul" and int(r["series"])==i and int(r["per_rep"])==1,"series")
        require(int(r["seed"])==SEED and r["band"]=="burst" and int(r["m"])==240,"input")
        require(all(int(r[k])>0 for k in CLOCKS),"clock")
        r["flags"]=flag(r,ref)
        r["flag"]=any(r["flags"])
        stamps.append(datetime.fromisoformat(r["start"].replace("Z","+00:00")))
    require(all(a<b for a,b in zip(stamps,stamps[1:])),"clock order")
    for key,group in groups.items():
        c=key[0]
        k,n,u=ROSTER[c]
        a,refs=methods(k,n)
        expected={"sameread",a,*refs}
        require(set(group[0,0])==expected and len(group)==2*PAIRS,"methods or pairs")
        require(int(key[2])==971*i+list(ROSTER).index(c),"schedule seed")
        for g in group.values():
            for name,r in g.items():
                require(tuple(int(r[t]) for t in ("k","n","uses"))==(k,n,u),"shape")
                old=src[k,n,"row8" if name=="sameread" else name]
                require(all(r[t]==old[t] for t in ("sha256","left_B","work_B")),"changed operands or storage")
                require(r["probe_reps"]==group[0,0][a]["probe_reps"],"probe repetitions")
    return groups,dict(series=i,intervals=len(rows),probe_p20_ns=f"{ref:.4f}",
                       flagged=sum(r["flag"] for r in rows),
                       **{k:sum(r["flags"][j] for r in rows)
                          for j,k in enumerate(("thread","process","probe"))})


def score(group,a,refs):
    # Compare medians of the complete plans after averaging each pair.
    keep,obs=estimates(group,(a,*refs),PAIRS)
    return keep,{key:min(v[1:])/v[0] for key,v in obs.items()}


def aggregate(rows):
    for n in (1,2):
        for bucket in ("inside","before","after","never","unavailable","all"):
            pool=[r for r in rows if r["n"]==n and (bucket=="all" or r["location"]==bucket)]
            if not pool:
                continue
            result=dict(n=n,location=bucket,cases=len(pool))
            for metric in ("direct","paired","local"):
                hits=Counter(r[metric] for r in pool)
                for label in ("faster","slower","held","insufficient"):
                    result[metric+"_"+label]=hits[label]
            yield result


def analyze(check):
    folder=ROOT/"burst"
    base=ROOT/"radix"
    with (base/"windows.csv").open() as handle:
        pred={(int(r["k"]),int(r["n"])):r for r in csv.DictReader(handle)
              if r["m"]=="240" and int(r["free"])==ROW_ONLY and r["reference"]=="all8"
              and r["method"]==methods(int(r["k"]),int(r["n"]))[0]}
    with gzip.open(base/"mul1.csv.gz","rt") as handle:
        src={(int(r["k"]),int(r["n"]),r["method"]):r for r in csv.DictReader(handle) if r["m"]=="240"}
    records=defaultdict(list)
    models=defaultdict(list)
    timing,report=[],[]
    for i in (1,2,3):
        with gzip.open(folder/f"mul{i}.csv.gz","rt") as handle:
            groups,meta=audit(list(csv.DictReader(handle)),i,src)
        report.append(meta)
        for key,group in sorted(groups.items()):
            c=key[0]
            k,n,u=ROSTER[c]
            a,refs=methods(k,n)
            for name in sorted(group[0,0]):
                entries=[v[name] for v in group.values()]
                timing.append(dict(case=c,k=k,n=n,uses=u,series=i,method=name,
                                   flagged=sum(r["flag"] for r in entries),
                                   **{x:"%.4f"%median(elapsed(r,x) for r in entries) for x in CLOCKS}))
            models[c].append(score(group,a,refs))
            for method,ref,names in [(a,"all8",refs),("sameread","row8",("row8",))]+[(a,y,(y,)) for y in refs]:
                records["burst",c,n,method,ref].append(compare(group,PAIRS,method,names))
    detail,summary=combine(records)
    out=[]
    for r in detail:
        if r["reference"]!="all8":
            continue
        c=r["case"]
        k,n,u=ROSTER[c]
        p=pred[k,n]
        stats=models[c]
        enough=all(len(o)==2*len(CLOCKS) for _,o in stats)
        result=classify(enough,[v for _,o in stats for v in o.values()])
        raw=median(o["all","wall_ns"] for _,o in stats)
        clean=median(o["clean","wall_ns"] for _,o in stats) if enough else 0
        out.append(dict(case=c,k=k,n=n,uses=u,method=r["method"],
                        predicted=p["kind"],low=p["start"],high=p["end"],location=window_kind(p,u),
                        kept=min(j for j,_ in stats),raw="%.6f"%raw,clean="%.6f"%clean if enough else "",
                        direct=result,paired=r["series_result"],local=r["local_result"]))
    require(len(out)==70,"coverage")
    out.sort(key=lambda r:(r["n"],r["k"],r["uses"]))
    for file,data in (("audit",report),("times",timing),("stability",detail),("filters",summary),
                      ("observed",out),("decisions",list(aggregate(out)))):
        save(folder/(file+".csv"),data,check)
    print("complete bursts",len(out),"intervals",sum(r["intervals"] for r in report),
          "flagged",sum(r["flagged"] for r in report))


if __name__=="__main__":
    cli=argparse.ArgumentParser(description=__doc__)
    cli.add_argument("--check",action="store_true")
    analyze(cli.parse_args().check)
