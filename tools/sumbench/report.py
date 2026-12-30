#!/usr/bin/env python3
"""Recompute paired results from the immutable sumbench observation logs."""
import argparse
import collections
import csv
import datetime as dt
import gzip
import io
import math
import statistics
from pathlib import Path

ROOT=Path(__file__).resolve().parents[2]
DEST=ROOT/"results"/"sumbench"
SEEDS=(8421,8422)
LONG=(8451,8452)
CLOCKS=("wall","cpu","thread")
CONTROL={"dense","csr","mode","bits","ddc4","ddc8","ddc16","ddc32","whole"}
PRIMARY=("rowsum","nosplit","trie","priced","prefix","free")
SETUPS={"grid-interleaved-64","grid-grouped-32","omit-256","rectangles-128",
        "binary-sparse","signed-uniform","corpus-uci-mushroom","corpus-mnist-3"}
PUBLIC={"uci","mnist","fashion","kmnist"}
med=statistics.median
def require(ok,detail):
    if not ok:
        raise ValueError(str(detail))

def table(path):
    op=gzip.open if path.suffix==".gz" else open
    with op(path,"rt",encoding="utf-8",newline="") as f:
        return list(csv.DictReader(f))

def emit(rows,path,check=False):
    buf=io.StringIO(newline="")
    w=csv.DictWriter(buf,fieldnames=list(rows[0]),lineterminator="\n")
    w.writeheader()
    for row in rows:
        w.writerow({k:f"{x:.8f}" if isinstance(x,float) else x for k,x in row.items()})
    data=buf.getvalue().encode()
    if check:
        require(path.read_bytes()==data,path)
    else:
        path.write_bytes(data)
    print(path.name,len(rows))

def roster():
    cases={}
    for d in table(DEST/"counts.csv"):
        a=cases.setdefault(d["case"],{})
        require(d["method"] not in a,d)
        a[d["method"]]=d
    require(len(cases)==48 and sum(map(len,cases.values()))==669,"fixture count")
    return cases

def valid(s,level):
    wall=s["wall_ns"]
    a=s["pre_ns"]/s["probe_reps"]
    b=s["post_ns"]/s["probe_reps"]
    return (0.85*level<=min(a,b)<=max(a,b)<=1.15*level and
            max(a,b)<=1.15*min(a,b) and
            all(0.95*wall<=s[k+"_ns"]<=1.05*wall for k in ("cpu","thread")))

def wanted(cases,phase,part):
    out={}
    for name,methods in cases.items():
        d=methods["dense"]
        public=d["group"] in PUBLIC
        if part=="long" and phase=="product":
            if name not in SETUPS:continue
            ns=(1,4)
        elif phase=="setup":
            if name not in SETUPS:continue
            ns=(0,)
        else:
            if (part=="public")!=public:continue
            ns=(1,4) if public else (1,4,16)
        ids=set(methods)|{"duplicate"}
        if phase=="setup":ids.remove("dense")
        else:ids.add("blas")
        for n in ns:out[name,n]=ids
    return out

def load(path,phase,seed,part,cases):
    pairs=12 if part=="long" else 8
    return load_schedule(path,phase,seed,cases,wanted(cases,phase,part),pairs)

def load_schedule(path,phase,seed,cases,expected,pairs):
    """Validate the complete roster and its paired permutation before judging."""
    batches=collections.defaultdict(list)
    jobs={}
    last=None
    for s in table(path):
        for k in ("pair","pass","position","reps","probe_reps","pre_ns","post_ns",
                  "cpu_ns","thread_ns","wall_ns","series","job","m","k","n","per_rep","order_seed"):
            s[k]=int(s[k])
        key=(s["case"],s["n"])
        d=cases[s["case"]]["dense"]
        require(s["series"]==seed and s["phase"]==phase and key in expected and
                d["group"]==s["group"] and int(d["m"])==s["m"] and int(d["k"])==s["k"],s)
        require(s["per_rep"]==(1 if phase=="setup" else 4),s)
        require(min(s[k] for k in ("reps","probe_reps","pre_ns","post_ns",
                                   "cpu_ns","thread_ns","wall_ns"))>0,s)
        t=dt.datetime.fromisoformat(s["start"].replace("Z","+00:00"))
        require(last is None or last<t,"nonmonotone observation time")
        last=t
        require(jobs.setdefault(s["job"],key)==key,"job")
        batches[key].append(s)
    require(set(jobs)==set(range(len(expected))) and set(batches)==set(expected),"missing jobs")
    result={}
    for key,items in batches.items():
        n=len(expected[key])
        require(len(items)==2*pairs*n and len({s["order_seed"] for s in items})==1,key)
        require(len({s["probe_reps"] for s in items})==1,key)
        level=med(s[t]/s["probe_reps"] for s in items for t in ("pre_ns","post_ns"))
        by={name:[] for name in sorted(expected[key])}
        for pair in range(pairs):
            seq=items[2*n*pair:2*n*(pair+1)]
            require(set(s["method"] for s in seq[:n])==expected[key],key)
            for j,s in enumerate(seq):
                require((s["pair"],s["pass"],s["position"])==(pair,j//n,j%n),s)
                require(s["method"]==seq[-1-j]["method"],"not reversed")
                s["ok"]=valid(s,level)
                by[s["method"]].append(s)
        for name,run in by.items():
            require(len(run)==2*pairs and len({s["reps"] for s in run})==1,(key,name))
        result[key]=by
    return result

def pair(x,y):
    return math.sqrt(x*y)

def time_per(s,clock):
    return s[clock+"_ns"]/(s["reps"]*s["per_rep"])

def good_indices(a,b):
    return [i for i in range(0,len(a),2) if all(q["ok"] for q in (a[i],a[i+1],b[i],b[i+1]))]

def compare(a,b):
    keep=good_indices(a,b)
    result={"kept":len(keep)}
    for clock in CLOCKS:
        ratios=[time_per(t,clock)/time_per(s,clock) for s,t in zip(a,b)]
        if clock=="wall":
            result["forward"]=med(ratios[0::2])
            result["reverse"]=med(ratios[1::2])
        result[clock]=med(pair(ratios[i],ratios[i+1]) for i in range(0,len(a),2))
        result[clock+"_stable"]=med(pair(ratios[i],ratios[i+1]) for i in keep) if keep else None
    return result

def guard(by,anchor="rowsum"):
    d=compare(by["duplicate"],by[anchor])
    return d["kept"]>=len(by[anchor])//4 and all(1/1.05<=d[k]<=1.05 for k in ("wall","wall_stable"))

def decision(d,control,required=4):
    if not control or d["kept"]<required:return "held"
    values=[d[k+suffix] for k in CLOCKS for suffix in ("","_stable")]
    if min(values)>1.05 and min(d["forward"],d["reverse"])>1:return "faster"
    if max(values)<1/1.05 and max(d["forward"],d["reverse"])<1:return "slower"
    return "held"

def append(out,suffix,vals):
    for k,v in vals.items():out[k+str(suffix)]=v

def times(a):
    keep=good_indices(a,a)
    result={"kept":len(keep),"reps":a[0]["reps"]}
    for clock in CLOCKS:
        t=[time_per(s,clock) for s in a]
        result[clock]=med(pair(t[i],t[i+1]) for i in range(0,len(a),2))
        result[clock+"_stable"]=med(pair(t[i],t[i+1]) for i in keep) if keep else None
    return result

def paired_row(common,a,b,two,guards):
    out=dict(common,method=a,reference=b)
    decisions=[]
    for j,runs in enumerate(two,1):
        d=compare(runs[a],runs[b])
        d["guard"]=int(guards[j-1])
        d["decision"]=decision(d,guards[j-1],len(runs[a])//4)
        decisions.append(d["decision"])
        append(out,j,d)
    out["result"]=decisions[0] if decisions[0]==decisions[1] else "held"
    return out

def summarize(cases,two,phase,anchor="rowsum",primary=PRIMARY,baselines=CONTROL):
    summary,paired,best=[],[],[]
    for key in sorted(two[0]):
        name,n=key
        by=[data[key] for data in two]
        require(by[0].keys()==by[1].keys(),key)
        d=cases[name]["dense"]
        common=dict(case=name,group=d["group"],m=int(d["m"]),k=int(d["k"]),n=n)
        guards=[guard(r,anchor) for r in by]
        for a in by[0]:
            t=dict(common,method=a)
            for j,runs in enumerate(by,1):
                append(t,j,dict(times(runs[a]),guard=int(guards[j-1])))
            summary.append(t)
            if a not in primary and a!="duplicate":continue
            refs=sorted(set(by[0])-{a,"duplicate"})
            if a=="duplicate":refs=[anchor]
            controls=[]
            for b in refs:
                p=paired_row(common,a,b,by,guards)
                paired.append(p)
                if b in baselines:controls.append(p)
            if not controls or phase=="setup":continue
            row=dict(common,method=a)
            for j in (1,2):
                k="wall"+str(j)
                p=min(controls,key=lambda x:x[k])
                append(row,j,dict(best=p["reference"],ratio=p[k]))
            votes=[x["result"] for x in controls]
            row["result"]="faster" if all(v=="faster" for v in votes) else (
                "slower" if "slower" in votes else "held")
            best.append(row)
    return summary,paired,best

def files(base,phase,part,seed,raw):
    if raw:return base/f"host84-{phase}-{part}-{seed}.csv"
    return base/"raw"/f"{phase}-{part}-{seed}.csv.gz"

def analyze(base,phase,part,raw):
    cases=roster()
    data=[load(files(base,phase,part,seed,raw),phase,seed,part,cases) for seed in (LONG if part=='long' else SEEDS)]
    return summarize(cases,data,phase)

def amortized(setup,product,required=4):
    prep={(t["case"],t["method"]):t for t in setup}
    out=[]
    for t in product:
        if t["case"] not in SETUPS or t["method"] in {"duplicate","blas"}:continue
        p=prep.get((t["case"],t["method"]))
        require(p is not None or t["method"]=="dense",t)
        row={k:t[k] for k in ("case","group","m","k","n","method")}
        for j in ("1","2"):
            enough=all(x["kept"+j]>=required and x["guard"+j] for x in (t,p) if x)
            setup_ns=p["wall"+j] if p else 0
            product_ns=t["wall"+j]
            append(row,j,dict(sufficient=int(enough),setup=setup_ns,product=product_ns))
            for uses in (1,2,4,8,16,32,64,128,256,1024):
                row[f"n{uses}_{j}"]=setup_ns+uses*product_ns
        out.append(row)
    return out

def main():
    parser=argparse.ArgumentParser()
    parser.add_argument("--check",action="store_true")
    parser.add_argument("--from-build",action="store_true",help="read unpacked local runs")
    parser.add_argument("--partial",choices=("setup","generated","public","long_setup","long_product"))
    parser.add_argument("--out",type=Path,default=DEST)
    args=parser.parse_args()
    base=ROOT/"build" if args.from_build else DEST
    results={}
    for phase,part in [("setup","all"),("product","generated"),("product","public"),
                       ("setup","long"),("product","long")]:
        tag="long_"+phase if part=="long" else ("setup" if phase=="setup" else part)
        if args.partial and args.partial!=tag:continue
        t,p,b=analyze(base,phase,part,args.from_build)
        results[tag]=t
        for kind,rows in [("times",t),("paired",p),("best",b)]:
            if rows:emit(rows,args.out/(tag+"_"+kind+".csv"),args.check)
    if not args.partial:
        rows=amortized(results["setup"],results["generated"]+results["public"])
        emit(rows,args.out/"amortized.csv",args.check)
        rows=amortized(results["long_setup"],results["long_product"],required=6)
        emit(rows,args.out/"long_amortized.csv",args.check)

if __name__=="__main__":
    main()
