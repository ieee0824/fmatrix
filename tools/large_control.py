"""Real 8192-square FP32 control, retained A, request+C <= 40 MiB.

Only run opens the USB port. Each row band is a separate command and
a separate verified file. freeze reads the previously checked whole C.
audit only uses the small, versioned plans, transcripts and measurements.
"""
import argparse
from datetime import datetime
from hashlib import sha256
import json
import math
import os
from pathlib import Path
import re
import subprocess
import sys
from tempfile import TemporaryDirectory
import time

from placement import write
from products import digest
from ref_trial import STATUS
from tiled_trial import N, reference

BUDGET=40<<20
BASE=Path("build/tiles-8192")
OUTPUT=Path("build/control-8192")
PLAN=Path("results/v29-control-plan.json")
PREFIX="results/pi-v29-control"
INTERVAL=5


def up4(n):
    return (n+3)&~3


def grid():
    # Exhaustively enumerate all widths and heights that can possibly fit.
    # This does not share the Go planner's search or dominance reductions.
    best=None
    for h in range(1,N+1):
        size=4*N*up4(h)+24
        if size+4*N+4*h>BUDGET:
            break
        p=(N+h-1)//h
        rows=(p-1)*up4(h)+up4(N-(p-1)*h)
        for w in range(1,N+1):
            if size+4*N*up4(w)+4*h*w>BUDGET:
                break
            q=(N+w-1)//w
            cols=(q-1)*up4(w)+up4(N-(q-1)*w)
            candidate=(4*N*(rows+p*cols)+24*p*q,size+4*N*up4(w)+4*h*w,h,w,p,q)
            if best is None or candidate<best:
                best=candidate
    if best!=(2147498768,41850072,1172,92,7,90):
        raise ValueError(f"unexpected grid {best}")
    return best


def pieces(path,full,rows):
    hashes=[]
    whole=sha256()
    with path.open("rb") as f:
        for h in rows:
            digest_one=sha256()
            remaining=4*h*N
            while remaining>0:
                data=f.read(min(remaining,1<<20))
                if not data:
                    raise ValueError("short matrix file")
                whole.update(data)
                digest_one.update(data)
                remaining-=len(data)
            hashes.append(digest_one.hexdigest())
        if f.read(1) or whole.hexdigest()!=full:
            raise ValueError("matrix differs from independent 8192 reference")
    return hashes


def skeleton():
    cost,peak,h,w,p,q=grid()
    return dict(version=29,mode=50,format="panel4",budget=BUDGET,cap_rows=h,
                cap_columns=w,rows=[h]*(p-1)+[N-(p-1)*h],columns=[w]*(q-1)+[N-(q-1)*w],
                peak=peak,requests=p*q,sent_bytes=cost-24*p*q,
                reference=reference(),interval=INTERVAL)


def freeze():
    data=skeleton()
    ref=data["reference"]
    if digest(BASE/"b.f32")!=ref["b_sha256"]:
        raise ValueError("B file mismatch")
    data["a_bands"]=pieces(BASE/"a.f32",ref["a_sha256"],data["rows"])
    data["c_bands"]=pieces(BASE/"c.f32",ref["output_sha256"],data["rows"])
    return data


def files(prefix,i):
    return Path(f"{prefix}-{i}.json"),Path(f"{prefix}-{i}.log"),OUTPUT/f"band-{i}.f32"


def command(client,plan,i,left):
    return [client,"-m",str(plan["rows"][i]),"-k",str(N),"-n",str(N),
            "-a",left,"-b",BASE/"b.f32","-format","panel4","-plan-version","29",
            "-tile-rows",str(plan["cap_rows"]),"-tile-cols",str(plan["cap_columns"]),
            "-tile-mib","40","-tile-reuse","-pack-output","-stream","-json"]


def validate_layout(r,plan,i):
    h=plan["rows"][i]
    tiles=r["tiles"]
    col=0
    a=4*h*N
    for t,w in zip(tiles,plan["columns"],strict=True):
        size=a+4*w*N
        if ((t.get("first_row",0),t["first_column"],t["m"],t["k"],t["n"])!=(0,col,h,N,w)
                or t["mode"]!=50 or t["format"]!="panel4" or not t["fits"] or not t["stream"]
                or t["input_bytes"]!=size or t["encoded_bytes"]!=size or t["output_bytes"]!=4*h*w
                or t.get("reused_bytes",0)!=(a if col else 0)
                or size+24+4*h*w>BUDGET or h*N*w>1<<36 or h*w>1<<24):
            raise ValueError(f"unexpected raw request in band {i} at column {col}")
        col+=w
    count=len(tiles)
    maximum=max(plan["columns"])
    if (col!=N or (r["m"],r["k"],r["n"])!=(h,N,N) or r["budget_bytes"]!=BUDGET
            or r["input_bytes"]!=a+4*N*N or r["output_bytes"]!=a or
            r["encoded_bytes"]!=count*a+4*N*N or r["reused_bytes"]!=(count-1)*a or
            r["sent_payload_bytes"]!=a+4*N*N or r["max_request_bytes"]!=24+a+4*maximum*N or
            r["max_product_bytes"]!=4*h*maximum or "layout_ns" in r or
            r["dense_requests_bytes"]!=count*(24+a)+4*N*N or
            r["max_request_plus_product_bytes"]!=24+a+4*maximum*(h+N)):
        raise ValueError("inconsistent band totals")


def trial(client,plan,prefix,i):
    record,log,out=files(prefix,i)
    if record.exists() or log.exists() or out.exists():
        raise ValueError("refusing to replace a prior trial")
    with TemporaryDirectory(dir="build") as folder:
        left=Path(folder)/"a.f32"
        h=plan["rows"][i]
        with (BASE/"a.f32").open("rb") as source,left.open("xb") as dest:
            source.seek(4*N*sum(plan["rows"][:i]))
            left_bytes=4*N*h
            while left_bytes:
                buf=source.read(min(left_bytes,1<<20))
                if not buf:
                    raise ValueError("short input")
                dest.write(buf)
                left_bytes-=len(buf)
        if digest(left)!=plan["a_bands"][i]:
            raise ValueError("row input differs from plan")
        args=command(client,plan,i,left)
        samples=[[0,os.getloadavg()[0]]]
        with log.open("x") as err:
            start=time.perf_counter_ns()
            with subprocess.Popen([*args,"-verify","-progress","-out",out,"mul"],
                                  stdout=subprocess.PIPE,stderr=err,text=True) as proc:
                while True:
                    try:
                        reply,_=proc.communicate(timeout=INTERVAL)
                        break
                    except subprocess.TimeoutExpired:
                        samples.append([time.perf_counter_ns()-start,os.getloadavg()[0]])
                dt=time.perf_counter_ns()-start
                samples.append([dt,os.getloadavg()[0]])
                if proc.returncode:
                    raise RuntimeError(f"fmctl failed, see {log}")
        r=dict(json.loads(reply),band=i,first_global_row=sum(plan["rows"][:i]),
               a_band_sha256=digest(left),disk_sha256=digest(out),process_ns=dt,load_samples=samples)
        with record.open("x") as f:
            json.dump(r,f,indent=2)
            f.write("\n")


def audit_band(r,log,plan,i,previous):
    validate_layout(r,plan,i)
    h=plan["rows"][i]
    expected=plan["c_bands"][i]
    status=[line for line in log.splitlines() if line.startswith("SD=")]
    reused=[line for line in log.splitlines() if line.startswith("reusing ")]
    count=len(r["tiles"])
    if (len(status)!=1 or not STATUS.fullmatch(status[0]) or
            r["band"]!=i or r["first_global_row"]!=sum(plan["rows"][:i]) or
            r["a_band_sha256"]!=plan["a_bands"][i] or
            r["disk_sha256"]!=expected or r["output_sha256"]!=expected or
            r["verified_elements"]!=h*N or log.count("checked rows 100%")!=count or
            reused!=[f"reusing {4*h*N} encoded left bytes"]*(count-1) or
            "left matrix unavailable" in log):
        raise ValueError("identity, reference or reuse mismatch")
    for t in r["tiles"]:
        stamp=datetime.fromisoformat(t["utc"].replace("Z","+00:00"))
        if not stamp.tzinfo or previous and stamp<=previous:
            raise ValueError("request chronology")
        previous=stamp
        stages=[t[field+"_ns"] for field in ("upload","command","download")]
        if (t["version"]!=29 or t["verified_elements"]!=t["m"]*t["n"]
                or t["verifier"] not in ("accelerate-fp64-exact","go-fp64")
                or t["different_from_rounded_fp64"] or t["max_normalized_error"]!=0
                or min(stages)<=0 or sum(stages)>t["transfer_compute_ns"]
                or not 0<t["device_us"]*1000<=t["command_ns"]
                or not 0<t["returned_bytes"]<=t["output_bytes"]
                or not 0<=t["packed_chunks"]<=(t["output_bytes"]+524287)//524288
                or (t["packed_chunks"]!=0)!=(t["returned_bytes"]<t["output_bytes"])
                or not re.fullmatch("[0-9a-f]{8}",t["checksum"])):
            raise ValueError("wrong verifier, residual, timing or result size")
    total=lambda field:sum(t[field] for t in r["tiles"])
    stage_ns=r["prepare_ns"]+r["transfer_compute_ns"]
    if (not 0<stage_ns<=r["process_ns"] or not r["prepare_ns"]>=total("prepare_ns")>0
            or any(r[key]!=total(key) for key in ("device_us","transfer_compute_ns",
                                                  "returned_bytes","verified_elements"))):
        raise ValueError("incorrect band aggregation")
    samples=r["load_samples"]
    if (len(samples)<3 or samples[0][0]!=0 or samples[-1][0]!=r["process_ns"] or
            any(not math.isfinite(v) or v<0 for _,v in samples)):
        raise ValueError("missing host observations")
    gaps=[(b[0]-a[0])/1e9 for a,b in zip(samples,samples[1:])]
    if min(gaps)<=0:
        raise ValueError("unordered load trace")
    loads=[v for _,v in samples]
    return previous,status[0],dict(band=i,first_row=r["first_global_row"],rows=h,
        requests=count,sent_bytes=r["sent_payload_bytes"],reused_bytes=r["reused_bytes"],
        peak_bytes=r["max_request_plus_product_bytes"],returned_bytes=r["returned_bytes"],
        device_s=r["device_us"]/1e6,upload_s=total("upload_ns")/1e9,download_s=total("download_ns")/1e9,
        prepare_s=r["prepare_ns"]/1e9,usb_compute_s=r["transfer_compute_ns"]/1e9,
        total_s=stage_ns/1e9,process_s=r["process_ns"]/1e9,
        verified=r["verified_elements"],retries=log.count("retry after serial timeout"),
        min_load=min(loads),max_load=max(loads),max_sample_gap_s=max(gaps),band_sha256=expected)


def main():
    p=argparse.ArgumentParser(description=__doc__)
    p.add_argument("op",choices=("freeze","run","audit"))
    p.add_argument("--prefix",default=PREFIX)
    p.add_argument("--client",default="build/fmctl-v29")
    p.add_argument("--resume",action="store_true",help="reuse closed, fully checked row bands")
    args=p.parse_args()
    if args.op=="freeze":
        print(json.dumps(freeze(),indent=2))
        return
    plan=json.loads(PLAN.read_text())
    if any(plan[k]!=v for k,v in skeleton().items()):
        raise ValueError("registered plan changed")
    if args.op=="run":
        if Path(args.prefix).parent not in (Path("build"),Path("results")):
            p.error("invalid output path")
        if not args.resume and any(f.exists() for i in range(len(plan["rows"])) for f in files(args.prefix,i)):
            p.error("results already present")
        if freeze()!=plan:
            raise ValueError("file mismatch before opening USB")
        OUTPUT.mkdir(exist_ok=True)
    previous=None
    stats=[]
    statuses=set()
    combined=sha256()
    for i in range(len(plan["rows"])):
        record,log,output=files(args.prefix,i)
        if args.op=="run" and not (args.resume and record.exists()):
            print("start row band",i,file=sys.stderr,flush=True)
            trial(args.client,plan,args.prefix,i)
        previous,status,row=audit_band(json.loads(record.read_text()),log.read_text(),plan,i,previous)
        statuses.add(status)
        if len(statuses)!=1:
            raise ValueError("board changed")
        stats.append(row)
        if args.op=="run":
            if digest(output)!=row["band_sha256"]:
                raise ValueError("on-disk band mismatch")
            with output.open("rb") as f:
                for block in iter(lambda:f.read(1<<20),b""):
                    combined.update(block)
            print("verified row band",i,row["total_s"],"s",row["retries"],"retries",file=sys.stderr,flush=True)
    if (sum(t["requests"] for t in stats)!=plan["requests"] or
            sum(t["sent_bytes"] for t in stats)!=plan["sent_bytes"] or
            sum(t["verified"] for t in stats)!=N*N or max(t["peak_bytes"] for t in stats)!=plan["peak"]):
        raise ValueError("incomplete output or inconsistent budget")
    if args.op=="run":
        if combined.hexdigest()!=plan["reference"]["output_sha256"]:
            raise ValueError("full output differs from both references")
        print("verified whole product",combined.hexdigest(),file=sys.stderr,flush=True)
    write(stats)


if __name__=="__main__":
    main()
