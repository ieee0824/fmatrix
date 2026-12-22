"""Strict, offline check of all Zero samples, including the untimed output."""
from collections import defaultdict
import csv
from datetime import datetime
from math import sqrt, isfinite
import re
from statistics import median
from pathlib import Path
import sys


def need(ok, what):
    if not ok:
        raise ValueError(what)


def check_case(series,tag):
    plan_path=series.paths("plan")[0]
    with plan_path.open() as f:
        plan=[row for row in csv.DictReader(f) if row["case"]==tag]
    methods=series.parameters()[tag]
    need(len(plan)==len(methods) and {r["method"] for r in plan}==set(methods),tag+" plan")
    plan={r["method"]:r for r in plan}
    ap,bp=series.paths(tag)
    log=bp.read_text().splitlines()
    need(log[:2]==[series.status]*2,tag+" status")
    checks={}
    retries=0
    for line in log[2:]:
        if "retry after serial timeout, op" in line:
            retries+=1
            continue
        need(line.startswith("verified "),"unexpected text in "+str(bp))
        row=dict(field.split("=",1) for field in line.split()[1:])
        name=row["method"]
        spec=plan[name]
        count=int(spec["m"])*int(spec["n"])
        need(name not in checks and row["seed"]==spec["seed"] and row["kind"]==spec["kind"] and
             row["shape"]=="x".join(spec[x] for x in "mkn") and int(row["count"])==count and
             0<=int(row["different"])<=count and re.fullmatch("[0-9a-f]{8}",row["checksum"]) and
             re.fullmatch("[0-9a-f]{64}",row["sha256"]), tag+" verify "+name)
        if series.ordered and tag not in ("before","after"):
            need(row.get("ordered_fp32")=="1" and 0<=int(row["over_limit"])<=count,
                 tag+" missing exact FP32 diagnostic")
        checks[name]=row
    need(set(checks)==set(plan),tag+" verification")
    with ap.open() as f:
        rows=list(csv.DictReader(f))
    groups=defaultdict(list)
    samples=defaultdict(list)
    prev=None
    for i,r in enumerate(rows):
        name=r["method"]
        spec=plan[name]
        j=int(r["round"])
        when=datetime.fromisoformat(r["utc"].replace("Z","+00:00"))
        need((prev is None or when>prev) and j==i//len(methods)-1 and int(r["order"])==i%len(methods)
             and name not in groups[j] and int(r["version"])==series.version and
             int(spec["rounds"])==series.rounds,tag+" ordering/version")
        prev=when
        groups[j].append(name)
        need(all(r[k]==spec[k] for k in ("kind","m","k","n","version","reps","request_bytes","left_bytes","crc")),
             tag+" changed shape or payload "+name)
        us=int(r["device_us"])
        ordered=series.ordered and tag not in ("before","after")
        limit=2.0 if name.startswith(("w4","w6","w8")) else 2e-5
        need(us>0 and int(r["reps"])>=1 and isfinite(float(r["max_error"])) and
             0<=float(r["max_error"]) and (ordered or float(r["max_error"])<=limit),tag+" arithmetic or clock")
        if j==-1:
            need(not any(r[k] for k in ["cycles","l1d_miss","overflow","midr"]),tag+" warm-up")
            continue
        need(r["overflow"]=="0" and r["midr"]=="410fb767" and r["cache_type"]=="1d152152"
             and 693<=int(r["cycles"])/us<=707 and 0<=int(r["l1d_miss"])<=int(r["l1d_access"]),
             f"{tag} PMU {name} in round {j}")
        samples[name].append(r)
    need(series.rounds%2==0 and len(rows)==len(methods)*(series.rounds+1),tag+" count")
    for j in range(0,series.rounds,2):
        need(groups[j]==groups[j+1][::-1],tag+" pair")
    for name in methods:
        need(len(samples[name])==series.rounds and len({r["max_error"] for r in samples[name]})==1,tag+" repeats")
    # All v29 paths used here keep the same order of the K terms.
    fp={checks[m]["sha256"] for m in methods if not m.startswith(("w4","w6","w8","reduce","sum"))}
    need(len(fp)<=1,tag+" FP32 representations disagree")
    for depth in ("sum64","sum80","sum96","sum128"):
        ordered={checks[m]["sha256"] for m in methods if m.split("-")[0]==depth}
        need(len(ordered)<=1,tag+" partial sums disagree")
    for name in methods:
        if name.startswith(("w4","w6","w8")):
            need(checks[name].get("integer_exact")=="1",tag+" exact quantized result")
    for group in (("w4-scalar","w4-pair","w4-pld","w4-stream"),
                  ("w8-scalar","w8-dual","w8-pair","w8-pld","w8-stream"),
                  ("w8-a16","w8-stream16","w8-wide16"),("w4-a16","w4-stream16","w4-line16"),
                  ("w6-linear","w6-scalar","w6-direct","w6-pld","w6-twice","w6-literal","w6-paired","w6-literal-pair")):
        need(len({checks[m]["sha256"] for m in group if m in checks})<=1,tag+" quantized layouts disagree")
    if tag in ("dx-head512","dx-head768") and (series.ordered or any(m.startswith("sum") for m in methods)):
        with Path(f"results/trace-{series.split}-{plan[methods[0]]['m']}.csv").open() as f:
            dots={int(r["depth"]):r for r in csv.DictReader(f)}
        for name in methods:
            depth=int(name.split("-")[0][3:]) if name.startswith("sum") else 4352
            ref=dots[depth]
            need(all(ref[k]==plan[name][k] for k in "mkn") and
                 ref["sha256"]==checks[name]["sha256"] and int(ref["range_violations"])==0 and
                 float(ref["max_norm_error"])<=float(ref["gamma"]) and
                 float(samples[name][0]["max_error"])==float("%.3g"%float(ref["max_norm_error"])) and
                 int(ref["over_limit"])==int(checks[name].get("over_limit",0)), "blocked sum reference "+name)
    if series.ordered and tag not in ("before","after"):
        need(len({r["over_limit"] for r in checks.values()})==1, "threshold counts disagree")
        count = int(next(iter(checks.values()))["over_limit"])
        print(f"{tag} ordered FP32 exact, FP64 gate failures={count}, diagnostic only",file=sys.stderr)
    return samples,checks,retries


def values(rows,k):
    return [int(r[k])/int(r["reps"]) for r in rows]


def comparison(base,candidate):
    ratios=[a/b for a,b in zip(base,candidate,strict=True)]
    pairs=[sqrt(a*b) for a,b in zip(ratios[::2],ratios[1::2],strict=True)]
    return median(ratios),median(pairs),min(pairs),max(pairs)


def without_retries(series,tag,original):
    """Remove a full balanced pair when a timed resident call was retried."""
    samples,checks,retries=original
    if not retries:
        return original
    path,log=series.paths(tag)
    with path.open() as f:
        allrows=list(csv.DictReader(f))
    slots=[r["method"] for r in allrows if r["round"]=="-1"]
    excluded=set()
    for line in log.read_text().splitlines():
        if "retry after serial timeout" not in line:
            continue
        when,which=line.split(" +0000 UTC retry after serial timeout, op ")
        op,slot=map(int,which.split(" index "))
        need(op in (16,17),"unsupported retry label")
        if op==16:
            continue
        ts=datetime.fromisoformat(when+"+00:00")
        following=next(r for r in allrows if datetime.fromisoformat(r["utc"].replace("Z","+00:00"))>ts)
        num=int(following["round"])
        need(slots[slot%8]==following["method"],"wrong slot for retry")
        if num>=0:
            excluded.update({num&~1,num|1})
    if excluded:
        print(f"{tag} excluded rounds {sorted(excluded)}",file=sys.stderr)
    new={name:[r for r in rows if int(r["round"]) not in excluded] for name,rows in samples.items()}
    need(all(len(v)>=2 for v in new.values()),"insufficient retry-free rounds")
    return new,checks,retries


def report(series,omit_retries=False):
    with series.paths("plan")[0].open() as f:
        expected=series.parameters()
        plan=list(csv.DictReader(f))
        need({r["case"] for r in plan}==set(expected),"unrecognized cases")
    allcases={tag:check_case(series,tag) for tag in expected}
    if omit_retries:
        allcases={tag:without_retries(series,tag,v) for tag,v in allcases.items()}
    for key in ("device_us","cycles","l1d_miss"):
        endpoints=[median(values(allcases[tag][0]["packed"],key)) for tag in ("before","after")]
        change=endpoints[1]/endpoints[0]-1
        print(f"{key} {endpoints[0]:.3f} to {endpoints[1]:.3f} ({100*change:+.4f}%)",file=sys.stderr)
        if key!="l1d_miss":
            need(abs(change)<=.02,"control drift")
    print(f"{len(plan)} verified results, {sum(len(v) for a,_,_ in allcases.values() for v in a.values())} timed products, "
          f"{sum(t[2] for t in allcases.values())} retries",file=sys.stderr)
    w=csv.writer(sys.stdout,lineterminator="\n")
    w.writerow("case m k n method base left right reps rounds us min_us max_us paired balanced min_pair max_pair cycles cycles_per_mac access misses mhz max_error different sha256 retries_case".split())
    for tag,(samples,checks,retries) in allcases.items():
        base=expected[tag][0]
        base_t=values(samples[base],"device_us")
        for name in expected[tag]:
            rows=samples[name]
            r=rows[0]
            m,k,n=[int(r[i]) for i in "mkn"]
            t=values(rows,"device_us")
            cycles=median(values(rows,"cycles"))
            left=int(r["left_bytes"])
            mhz=median([int(x["cycles"])/int(x["device_us"]) for x in rows])
            metrics=(median(t),min(t),max(t),*comparison(base_t,t),cycles,cycles/(m*k*n),
                     median(values(rows,"l1d_access")),median(values(rows,"l1d_miss")),mhz)
            w.writerow([tag,m,k,n,name,base,left,int(r["request_bytes"])-24-left,r["reps"],len(t),
                        *(f"{v:.6f}" for v in metrics),r["max_error"],checks[name]["different"],
                        checks[name]["sha256"],retries])
