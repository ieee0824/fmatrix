"""Factor compression, retained A and tile selection under the same 1 MiB cap.

freeze/audit are offline. Only run opens USB. Each product has one
measurement, independently recorded host load and an on-disk digest.
"""
import argparse
import json
from math import isfinite, sqrt
import os
from pathlib import Path
from statistics import median
import subprocess
import sys
from tempfile import TemporaryDirectory
import time

from placement import write
from products import CASES, inputs, digest
from ref_trial import STATUS
from reuse_trial import reference, validate_measurements

PLAN=Path("results/v29-equal-plan.json")
RAW=Path("results/pi-v29-equal.jsonl")
COMMON=("repeat","raw","fixed","adapt")
CASES29={"diagonal":(*COMMON,"patch16","patch8"),
         "normal":(*COMMON,"strip-fixed","strip-adapt")}
METHODS={"repeat":"panel4","raw":"panel4","fixed":"panel4-24","adapt":"panel4-24",
         "strip-fixed":"vector4-w32h128-24","strip-adapt":"vector4-w32h128-24",
         "patch8":"patch8-combined","patch16":"patch16-combined"}
MODE={"panel4":50,"panel4-24":51,"vector4-w32h128-24":49,
      "patch16-combined":54,"patch8-combined":56}
ADJUST={"adapt","strip-adapt","patch8","patch16"}
# Even-order Williams design. Include each order and its reverse
# consecutively to balance within-pair trends as well as position.
BASE=(0,1,5,2,4,3)
ORDERS=[tuple((p+j)%6 for p in seq) for j in range(6) for seq in (BASE,BASE[::-1])]
SAMPLE_S=2


def schedule():
    for i,order in enumerate(ORDERS):
        for case in (tuple(CASES29) if i%2==0 else tuple(reversed(CASES29))):
            for pos,index in enumerate(order):
                yield case,i,pos,CASES29[case][index]


def expected_tiles(case,name):
    if name not in ADJUST:
        return [(i,j,256,128) for i in (0,256) for j in range(0,512,128)]
    if case=="normal":
        return [(0,j,512,32) for j in range(0,512,32)]
    width=352 if name=="adapt" else 424
    return [(0,0,512,width),(0,width,512,512-width)]


def describe(rec,case,name):
    if name not in CASES29[case]:
        raise ValueError("wrong strategy for case")
    method=METHODS[name]
    parts=rec["tiles"]
    checked=[]
    for t,coords in zip(parts,expected_tiles(case,name),strict=True):
        row,col,h,w=coords
        size=t["encoded_bytes"]
        saved=t.get("reused_bytes",0)
        if ((t.get("first_row",0),t["first_column"],t["m"],t["n"])!=coords or
                t["k"]!=512 or t["format"]!=method or t["mode"]!=MODE[method] or
                not t["stream"] or not t["fits"] or t["output_bytes"]!=4*h*w or
                t["input_bytes"]!=4*512*(h+w) or not 0<=saved<size or
                size+24+4*h*w>1<<20 or (saved>0)!=(col>0 and name!="repeat")):
            raise ValueError("grid, mode or reuse mismatch")
        if method=="panel4" and (size!=4*512*(h+w) or saved not in (0,4*512*h)):
            raise ValueError("raw padding or A mismatch")
        checked.append([row,col,h,w,size,saved])
    logical=sum(t[4] for t in checked)
    reused=sum(t[5] for t in checked)
    peak=max(t[4]+24+4*t[2]*t[3] for t in checked)
    sent=logical-reused
    if ((rec["m"],rec["k"],rec["n"])!=(512,)*3 or
            rec["input_bytes"]!=2<<20 or rec["output_bytes"]!=1<<20 or
            rec["budget_bytes"]!=1<<20 or rec["encoded_bytes"]!=logical or
            rec.get("reused_bytes",0)!=reused or rec.get("sent_payload_bytes",logical)!=sent or
            rec["max_request_bytes"]!=max(t[4]+24 for t in checked) or
            rec["max_product_bytes"]!=max(4*t[2]*t[3] for t in checked) or
            rec["max_request_plus_product_bytes"]!=peak or
            rec["dense_requests_bytes"]!=sum(t["input_bytes"]+24 for t in parts) or
            ("layout_ns" in rec)!=(name in ADJUST)):
        raise ValueError("aggregate mismatch")
    return dict(case=case,name=name,method=method,encoded=logical,reused=reused,
                sent=sent,peak=peak,tiles=checked)


def prepare(client,generator):
    commands={}
    layouts=[]
    for case,names in CASES29.items():
        args=[client,*inputs(CASES[case],generator),"-tile-mib","1","-plan-version","29"]
        if case=="diagonal":
            args.append("-pack-output")
        for name in names:
            cmd=[*args,"-format",METHODS[name]]
            if name!="repeat":
                cmd.append("-tile-reuse")
            if name in ADJUST:
                cmd.append("-tile-packed")
            elif name!="raw":
                cmd.extend(["-tile-rows","256","-tile-cols","128"])
            rec=json.loads(subprocess.check_output([*cmd,"plan"]))
            commands[case,name]=cmd
            layouts.append(describe(rec,case,name))
    return commands,dict(version=29,schedule=list(map(list,schedule())),layouts=layouts,
                         reference=reference(),sample_s=SAMPLE_S)


def trial(cmd,dest,key):
    first=os.getloadavg()[0]
    start=time.perf_counter_ns()
    samples=[[0,first]]
    with subprocess.Popen([*cmd,"-verify","-out",dest,"mul"],
                          text=True,stdout=subprocess.PIPE,stderr=subprocess.PIPE) as proc:
        while True:
            try:
                out,err=proc.communicate(timeout=SAMPLE_S)
                break
            except subprocess.TimeoutExpired:
                samples.append([time.perf_counter_ns()-start,os.getloadavg()[0]])
        duration=time.perf_counter_ns()-start
        samples.append([duration,os.getloadavg()[0]])
        print(err,end="",file=sys.stderr,flush=True)
        if proc.returncode:
            raise RuntimeError(f"failed product {key}")
    case,i,pos,name=key
    rec=json.loads(out)
    return dict(rec,case=case,round=i,order=pos,name=name,process_ns=duration,
                load1_before=first,load1_after=samples[-1][1],load_samples=samples,
                disk_sha256=digest(dest),trace=err.splitlines(),
                retries=err.count("retry after serial timeout"))


def validate(r,key,plan,checks,prev):
    case,i,pos,name=key
    trace=r["trace"]
    expected=plan["reference"][case]
    statuses=[line for line in trace if line.startswith("SD=")]
    if (len(statuses)!=1 or not STATUS.fullmatch(statuses[0]) or
            r["retries"]!=sum("retry after serial timeout" in line for line in trace)):
        raise ValueError("wrong app, missing or extra status or retry")
    target,=[t for t in plan["layouts"] if (t["case"],t["name"])==(case,name)]
    if ((r["case"],r["round"],r["order"],r["name"])!=key or
            describe(r,case,name)!=target or r["output_sha256"]!=expected or
            r["disk_sha256"]!=expected or r["verified_elements"]!=512*512 or
            r["returned_bytes"]!=(526336 if case=="diagonal" else 1<<20)):
        raise ValueError("wrong sequence, layout or result")
    prev,total=validate_measurements(r,case,prev,checks,29)
    samples=r["load_samples"]
    if (len(samples)<2 or samples[0]!=[0,r["load1_before"]] or
            samples[-1]!=[r["process_ns"],r["load1_after"]] or
            any(not isfinite(v) or v<0 for _,v in samples)):
        raise ValueError("host load endpoints")
    gaps=[(b[0]-a[0])/1e9 for a,b in zip(samples,samples[1:])]
    if min(gaps)<=0:
        raise ValueError("host load chronology")
    loads=[v for _,v in samples]
    return prev,dict(r,total_ns=total,load_min=min(loads),load_max=max(loads),
                     max_gap=max(gaps),status=statuses[0],
                     upload_ns=sum(t["upload_ns"] for t in r["tiles"]),
                     download_ns=sum(t["download_ns"] for t in r["tiles"]))


def run(commands,plan,path):
    checks={}
    prev=None
    with TemporaryDirectory(dir="build") as tmp,path.open("x") as f:
        for key in schedule():
            case,i,pos,name=key
            dest=Path(tmp)/f"{case}-{i}-{name}.f32"
            print(*key,file=sys.stderr,flush=True)
            r=trial(commands[case,name],dest,key)
            print(json.dumps(r),file=f,flush=True)
            prev,checked=validate(r,key,plan,checks,prev)
            print("verified",*key,round(checked["total_ns"]/1e9,4),file=sys.stderr,flush=True)
            dest.unlink()


def consistent(a,b):
    high=max(a["load_max"],b["load_max"])
    return (not (a["retries"] or b["retries"]) and
            max(a["max_gap"],b["max_gap"])<=3 and high<=8 and
            high-min(a["load_min"],b["load_min"])<=1)


def analyze(rows,plan):
    if (plan["reference"]!=reference() or plan["schedule"]!=list(map(list,schedule())) or
            len(plan["layouts"])!=12 or plan["version"]!=29 or plan["sample_s"]!=SAMPLE_S):
        raise ValueError("plan mismatch")
    checks,by={},{}
    statuses=set()
    prev=None
    for r,key in zip(rows,schedule(),strict=True):
        prev,verified=validate(r,key,plan,checks,prev)
        statuses.add(verified["status"])
        by[key[0],key[1],key[3]]=verified
    if len(statuses)!=1:
        raise ValueError("mixed board status")
    for case,names in CASES29.items():
        others=[("raw","repeat"),("adapt","fixed")]
        if case=="diagonal":
            others.extend([("patch8","patch16"),("patch8","adapt")])
        else:
            others.extend([("strip-adapt","strip-fixed"),("strip-adapt","adapt")])
        for name,base in [*((x,"raw") for x in names),*others]:
            curr=[by[case,i,name] for i in range(len(ORDERS))]
            pairs=[(by[case,i,base],r) for i,r in enumerate(curr)]
            ratios=[a["total_ns"]/b["total_ns"] for a,b in pairs]
            balanced=[sqrt(x*y) for x,y in zip(ratios[::2],ratios[1::2])]
            same=[v for v,(a,b) in zip(ratios,pairs) if consistent(a,b)]
            no_retry=[v for v,(a,b) in zip(ratios,pairs) if not(a["retries"] or b["retries"])]
            med=lambda k,scale=1e6:median(r.get(k,0)/scale for r in curr)
            one=curr[0]
            yield dict(case=case,name=name,base=base,rounds=len(curr),requests=len(one["tiles"]),
                 sent_bytes=one.get("sent_payload_bytes",one["encoded_bytes"]),
                 peak_bytes=one["max_request_plus_product_bytes"],returned_bytes=one["returned_bytes"],
                 layout_ms=med("layout_ns"),prepare_ms=med("prepare_ns"),upload_ms=med("upload_ns"),
                 device_ms=med("device_us",1e3),download_ms=med("download_ns"),total_ms=med("total_ns"),
                 process_ms=med("process_ns"),paired=median(ratios),minimum=min(ratios),
                 maximum=max(ratios),balanced=median(balanced),wins=sum(t>1 for t in ratios),
                 retries=sum(r["retries"] for r in curr),clean_pairs=len(no_retry),
                 clean=median(no_retry) if no_retry else "",similar_pairs=len(same),
                 similar=median(same) if same else "",max_load=max(r["load_max"] for r in curr),
                 device_ratio=median(a["device_us"]/b["device_us"] for a,b in pairs),
                 output_sha256=one["output_sha256"])


def main():
    p=argparse.ArgumentParser(description=__doc__)
    p.add_argument("op",choices=("freeze","run","audit"))
    p.add_argument("--client",default="build/fmctl-v29")
    p.add_argument("--generator",default="build/fmfiles-v29")
    p.add_argument("--path",type=Path,default=RAW)
    args=p.parse_args()
    if args.op in ("freeze","run"):
        commands,plan=prepare(args.client,args.generator)
        if args.op=="freeze":
            print(json.dumps(plan,indent=2))
            return
        if plan!=json.loads(PLAN.read_text()) or args.path.parent not in (Path("results"),Path("build")):
            raise ValueError("check registered plan or path before using USB")
        run(commands,plan,args.path)
    with args.path.open() as f:
        write(list(analyze(map(json.loads,f),json.loads(PLAN.read_text()))))


if __name__=="__main__":
    main()
