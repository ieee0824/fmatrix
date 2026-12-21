"""Six counterbalanced pairs of full-size 8192-square products.

'freeze' and 'audit' are offline. Only 'run' opens the USB device. New
files are created per trial so an interruption cannot replace evidence.
"""
import argparse
import csv
from datetime import datetime
import json
import math
import os
from pathlib import Path
from statistics import median
import subprocess
import sys
from tempfile import TemporaryDirectory
import time

from products import digest, inputs
from reuse_trial import APP_STATUS
from tiled_trial import CASE, N, W, PLAN, audit, plan, reference
from usb_report import similar_load

REGISTERED = Path("results/v28-large-plan.json")
PREFIX = "results/pi-v28-large"
ORDER = ("full","keep","keep","full","full","keep")
SAMPLE_SECONDS = 5


def schedule():
    for i,first in enumerate(ORDER):
        for pos,name in enumerate((first,"keep" if first=="full" else "full")):
            yield i,pos,name


def paths(prefix,i,pos,name):
    return tuple(Path(f"{prefix}-{i}{pos}-{name}.{ext}") for ext in ("json","log"))


def byte_counts(r,name):
    left = 2433344
    sizes = [0]+[left if name=="keep" else 0]*(N//W-1)
    logical, saved = 64563264, sum(sizes)
    if (name not in ("full","keep") or r["encoded_bytes"]!=logical or
            [p.get("reused_bytes",0) for p in r["tiles"]]!=sizes or
            r.get("reused_bytes",0)!=saved or
            r.get("sent_payload_bytes",logical)!=logical-saved or
            r.get("budget_bytes")!=40<<20):
        raise ValueError("retained or transmitted payload differs")
    return dict(encoded_bytes=logical,reused_bytes=saved,sent_payload_bytes=logical-saved,
                per_tile_reused_bytes=sizes)


def prepare(client,generator):
    args=[client,*inputs(CASE,generator),"-plan-version","28","-format","patch16-combined",
          "-tile-mib","40","-tile-packed","-pack-output"]
    expected=json.loads(PLAN.read_text())
    commands,counts={},{}
    for name in ("full","keep"):
        cmd=[*args,*(["-tile-reuse"] if name=="keep" else [])]
        r=json.loads(subprocess.check_output([*cmd,"plan"]))
        if plan(r)!=expected:
            raise ValueError("tile boundaries, mode or byte sizes differ")
        counts[name]=byte_counts(r,name)
        commands[name]=cmd
    return commands,dict(version=28,order=[list(key) for key in schedule()],
                         reference=reference(),plan=expected,counts=counts,
                         load_sample_seconds=SAMPLE_SECONDS)


def pair_stats(rec, trace, key, expected, ref):
    i,pos,name=key
    if (rec["round"],rec["order"],rec["name"])!=key:
        raise ValueError("wrong round or order")
    report=audit(rec,expected,ref,version=28)
    counts=byte_counts(rec,name)
    samples=rec["load_samples"]
    previous=-1
    for stamp,load in samples:
        if not previous<stamp<=rec["process_ns"] or not math.isfinite(load) or load<0:
            raise ValueError("invalid host sampling")
        previous=stamp
    if (len(samples)<3 or samples[0]!=[0,rec["load1_before"]] or
            samples[-1]!=[rec["process_ns"],rec["load1_after"]]):
        raise ValueError("incomplete load trace")
    status = [s for s in trace.splitlines() if s.startswith("SD=")]
    retries = trace.count("retry after serial timeout")
    reuse_log = [s for s in trace.splitlines() if s.startswith("reusing ")]
    if (len(status)!=1 or not APP_STATUS.fullmatch(status[0]) or
            trace.count("checked rows 100%")!=N//W or
            reuse_log!=["reusing 2433344 encoded left bytes"]*(7 if name=="keep" else 0) or
            "left matrix unavailable" in trace or
            rec["disk_sha256"]!=ref["output_sha256"] or
            report["returned_bytes"]!=146929408 or report["packed_chunks"]!=512):
        raise ValueError("unexpected image, progress, output or reuse count")
    loads=[v for _,v in samples]
    peak_gap=max(b[0]-a[0] for a,b in zip(samples,samples[1:]))
    return dict(round=i,order=pos,name=name,version=28,
                sent_bytes=counts["sent_payload_bytes"],reused_bytes=counts["reused_bytes"],
                peak_bytes=rec["max_request_plus_product_bytes"],returned_bytes=report["returned_bytes"],
                retries=retries,load_mean=sum(loads)/len(loads),load_min=min(loads),load_max=max(loads),
                max_sample_gap_s=peak_gap/1e9,load1_before=loads[0],load1_after=loads[-1],
                layout_s=report["layout_ns"]/1e9,prepare_s=report["prepare_ns"]/1e9,
                upload_s=report["upload_ns"]/1e9,device_s=report["device_us"]/1e6,
                download_s=report["download_ns"]/1e9,usb_compute_s=report["transfer_compute_ns"]/1e9,
                total_s=(report["layout_ns"]+report["prepare_ns"]+report["transfer_compute_ns"])/1e9,
                process_s=report["process_ns"]/1e9,output_sha256=report["output_sha256"])


def trial(cmd,path,log,key):
    with TemporaryDirectory(dir="build") as d, log.open("x") as err:
        dest=Path(d)/"product.f32"
        samples=[[0,os.getloadavg()[0]]]
        start=time.perf_counter_ns()
        with subprocess.Popen([*cmd,"-progress","-verify","-out",dest,"mul"],
                              text=True,stdout=subprocess.PIPE,stderr=err) as proc:
            while True:
                try:
                    out,_=proc.communicate(timeout=SAMPLE_SECONDS)
                    break
                except subprocess.TimeoutExpired:
                    samples.append([time.perf_counter_ns()-start,os.getloadavg()[0]])
            dt=time.perf_counter_ns()-start
            samples.append([dt,os.getloadavg()[0]])
            if proc.returncode:
                raise RuntimeError(f"fmctl failed, inspect {log}")
        if dest.stat().st_size!=4*N*N:
            raise ValueError("incorrect on-disk size")
        rec=dict(json.loads(out),round=key[0],order=key[1],name=key[2],disk_sha256=digest(dest),
                 process_ns=dt,load1_before=samples[0][1],load1_after=samples[-1][1],load_samples=samples)
        with path.open("x") as f:
            json.dump(rec,f,indent=2)
            f.write("\n")


def effects(data):
    if [(r["round"],r["order"],r["name"]) for r in data]!=list(schedule()):
        raise ValueError("missing or reordered pair")
    by={(r["round"],r["name"]):r for r in data}
    pairs=[(by[i,"full"],by[i,"keep"]) for i in range(len(ORDER))]
    for key in ("upload_s","device_s","download_s","usb_compute_s","total_s","process_s"):
        x=[a[key]/b[key] for a,b in pairs]
        usual=[v for v,(a,b) in zip(x,pairs) if not(a["retries"] or b["retries"]) and similar_load(a,b)]
        # In addition to the endpoint comparison, require *every* load
        # sample of the matched pair to lie in an interval of width one.
        tight=[v for v,(a,b) in zip(x,pairs) if not(a["retries"] or b["retries"])
               and max(a["load_max"],b["load_max"])<=8
               and max(a["load_max"],b["load_max"])-min(a["load_min"],b["load_min"])<=1
               and max(a["max_sample_gap_s"],b["max_sample_gap_s"])<=7.5]
        balanced=[math.sqrt(a*b) for a,b in zip(x[::2],x[1::2])]
        order=lambda tag:median(v for v,first in zip(x,ORDER) if first==tag)
        yield dict(metric=key,full_median_s=median(a[key] for a,b in pairs),
                   keep_median_s=median(b[key] for a,b in pairs),
                   median_saved_s=median(a[key]-b[key] for a,b in pairs),
                   paired=median(x),minimum=min(x),maximum=max(x),
                   balanced=median(balanced),full_first=order("full"),keep_first=order("keep"),
                   faster=sum(v>1 for v in x),pairs=len(x),similar_pairs=len(usual),
                   similar_ratio=median(usual) if usual else "",tight_pairs=len(tight),
                   tight_ratio=median(tight) if tight else "")


def write(rows):
    w=csv.DictWriter(sys.stdout,fieldnames=list(rows[0]),lineterminator="\n")
    w.writeheader()
    for r in rows:
        w.writerow({k:f"{v:.6f}" if isinstance(v,float) else v for k,v in r.items()})


def main():
    p=argparse.ArgumentParser(description=__doc__)
    p.add_argument("op",choices=("freeze","run","audit","effects"))
    p.add_argument("--client",default="build/fmctl-v28")
    p.add_argument("--generator",default="build/fmfiles-v28")
    p.add_argument("--prefix",default=PREFIX)
    args=p.parse_args()
    if args.op in ("freeze","run"):
        commands,plan28=prepare(args.client,args.generator)
        if args.op=="freeze":
            print(json.dumps(plan28,indent=2))
            return
        if Path(args.prefix).parent not in (Path("build"),Path("results")):
            p.error("use build/NAME or results/NAME")
        if any(path.exists() for key in schedule() for path in paths(args.prefix,*key)):
            p.error("refusing to replace an existing file")
        if plan28!=json.loads(REGISTERED.read_text()):
            raise ValueError("pre-registered plan differs before opening USB")
    ref=reference()
    expected=json.loads(PLAN.read_text())
    frozen=json.loads(REGISTERED.read_text())
    if (frozen["order"]!=[list(key) for key in schedule()] or frozen["plan"]!=expected or
            frozen["reference"]!=ref or frozen["version"]!=28):
        raise ValueError("registered schedule or reference differs")
    rows=[]
    prior=None
    for key in schedule():
        path,log=paths(args.prefix,*key)
        if args.op=="run":
            print("start",*key,file=sys.stderr,flush=True)
            trial(commands[key[2]],path,log,key)
        r=json.loads(path.read_text())
        stats=pair_stats(r,log.read_text(),key,expected,ref)
        if byte_counts(r,key[2])!=frozen["counts"][key[2]]:
            raise ValueError("unexpected payload")
        for tile in r["tiles"]:
            now=datetime.fromisoformat(tile["utc"].replace("Z","+00:00"))
            if prior is not None and now<=prior:
                raise ValueError("time order")
            prior=now
        rows.append(stats)
        if args.op=="run":
            print("verified",*key,stats["total_s"],"s",stats["retries"],"retries",file=sys.stderr,flush=True)
    write(list(effects(rows)) if args.op=="effects" else rows)


if __name__=="__main__":
    main()
