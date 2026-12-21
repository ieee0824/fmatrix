"""Retaining the encoded left matrix. Only 'run' opens a physical port."""
import argparse
import csv
from datetime import datetime
import json
from math import sqrt
import os
from pathlib import Path
import re
from statistics import median
import subprocess
import sys
from tempfile import TemporaryDirectory
import time

from products import CASES, inputs, digest
from usb_report import similar_load, load_range

METHODS = {"diagonal":"patch16-combined","normal":"vector4-w32h128-24"}
NAMES = ("raw", "fixed", "panels", "keep")
# Every position twice per method, every pair in both orders, with four
# adjacent forward-reverse pairs. Independent of the acquired timings.
ORDERS = ((0,1,2,3),(3,2,1,0), (1,2,3,0),(0,3,2,1),
          (2,3,0,1),(1,0,3,2), (3,0,1,2),(2,1,0,3))
PLAN = Path("results/v28-grid-plan.json")
RAW = Path("results/pi-v28-retain.jsonl")
APP_STATUS = re.compile(r"SD=1 slot=[01] generation=\d+ app=53464 CRC=edfbe240 sd_error=00000000 USB=1")


def reference():
    refs = {}
    with Path("results/v27-crosscheck.csv").open() as f:
        for r in csv.DictReader(f):
            sha = r["output_sha256"]
            if refs.setdefault(r["case"],sha) != sha:
                raise ValueError("prior output hashes disagree")
    if set(refs)!=set(METHODS):
        raise ValueError("missing independent reference")
    return refs


def describe(record, case, mode):
    parts = record["tiles"]
    target = "vector4-w32h128" if mode == "raw" else METHODS[case]
    adjusted = mode in ("panels","keep")
    shapes = []
    if adjusted:
        widths = [424,88] if case=="diagonal" else [32]*16
        for i,n in enumerate(widths):
            shapes.append((0,sum(widths[:i]),512,n))
    else:
        shapes = [(i,j,128,256) for i in range(0,512,128) for j in range(0,512,256)]
    actual = []
    for part,want in zip(parts,shapes,strict=True):
        row,col,m,n=want
        size = part["encoded_bytes"]
        saved = part.get("reused_bytes",0)
        if ((part.get("first_row",0),part["first_column"],part["m"],part["n"])!=want or
                part["k"]!=512 or part["format"]!=target or
                part["mode"]!={"vector4-w32h128":43,"patch16-combined":54,
                               "vector4-w32h128-24":49}[target] or
                not part["fits"] or not part["stream"] or
                part["output_bytes"]!=4*m*n or part["input_bytes"]!=4*512*(m+n) or
                not 0<=saved<size or size+24+4*m*n > 1<<20 or
                (saved>0)!=(mode=="keep" and col>0)):
            raise ValueError("bad tile plan")
        actual.append([row,col,m,n,size,saved])
    encoded=sum(r[4] for r in actual)
    reused=sum(r[5] for r in actual)
    peak=max(r[4]+24+4*r[2]*r[3] for r in actual)
    if ((record["m"],record["k"],record["n"])!=(512,)*3 or
            record["input_bytes"]!=2<<20 or record["output_bytes"]!=1<<20 or
            record["budget_bytes"]!=1<<20 or record["encoded_bytes"]!=encoded or
            record["max_request_bytes"]!=max(r[4]+24 for r in actual) or
            record["max_product_bytes"]!=max(4*r[2]*r[3] for r in actual) or
            record["dense_requests_bytes"]!=sum(r["input_bytes"]+24 for r in parts) or
            record.get("reused_bytes",0)!=reused or
            record.get("sent_payload_bytes",encoded)!=encoded-reused or
            record["max_request_plus_product_bytes"]!=peak or
            ("layout_ns" in record)!=adjusted):
        raise ValueError("inconsistent request totals")
    if mode=="keep" and encoded-reused!={"normal":1829236,"diagonal":206324}[case]:
        raise ValueError("retained payload should equal one compressed input pair")
    return dict(case=case,name=mode,method=target,encoded=encoded,reused=reused,
                sent=encoded-reused,peak=peak,tiles=actual)


def prepare(client, generator):
    cmds,plan={},[]
    for case,method in METHODS.items():
        base=[client,*inputs(CASES[case],generator),"-tile-mib","1","-plan-version","28"]
        if case=="diagonal":
            base.append("-pack-output")
        for mode in NAMES:
            cmd=base+["-format","vector4-w32h128" if mode=="raw" else method]
            if mode in ("panels","keep"):
                cmd.append("-tile-packed")
            if mode=="keep":
                cmd.append("-tile-reuse")
            info=json.loads(subprocess.check_output([*cmd,"plan"]))
            plan.append(describe(info,case,mode))
            cmds[case,mode]=cmd
    return cmds,plan


def schedule():
    for i,order in enumerate(ORDERS):
        for case in (tuple(METHODS) if i%2==0 else tuple(reversed(METHODS))):
            for pos,idx in enumerate(order):
                yield case,i,pos,NAMES[idx]


def read_records(path):
    """Require one stable image and account for USB retries in the side log."""
    lines = path.with_suffix(".log").read_text().splitlines()
    marked, statuses, retries = [],set(),[]
    pending = False
    for line in lines:
        if line.startswith("SD="):
            if not APP_STATUS.fullmatch(line):
                raise ValueError("wrong firmware")
            if not pending:
                raise ValueError("missing or duplicate status")
            statuses.add(line)
            pending = False
        elif "retry after serial timeout" in line:
            if not retries:
                raise ValueError("unidentified retry")
            retries[-1]+=1
        elif line.partition(" ")[0] in METHODS:
            if pending:
                raise ValueError("missing status")
            pending = True
            marked.append(line)
            retries.append(0)
    if (len(statuses)!=1 or pending or
            marked!=[" ".join(map(str,key)) for key in schedule()]):
        raise ValueError("incomplete or mixed log")
    for line,count in zip(path.read_text().splitlines(),retries,strict=True):
        row=json.loads(line)
        if row["retries"]!=count:
            raise ValueError("retry count differs")
        yield row


def trial(client,generator):
    cmds,plan=prepare(client,generator)
    if plan!=json.loads(PLAN.read_text()):
        raise ValueError("plan changed; USB has not been opened")
    refs=reference()
    with TemporaryDirectory(dir="build") as folder:
        for case,i,pos,name in schedule():
            dest=Path(folder)/f"{case}-{i}-{name}.f32"
            print(case,i,pos,name,file=sys.stderr,flush=True)
            before=os.getloadavg()[0]
            start=time.perf_counter_ns()
            p=subprocess.run([*cmds[case,name],"-verify","-out",dest,"mul"],
                             capture_output=True,text=True)
            elapsed=time.perf_counter_ns()-start
            after=os.getloadavg()[0]
            print(p.stderr,end="",file=sys.stderr,flush=True)
            p.check_returncode()
            rec=json.loads(p.stdout)
            rec.update(case=case,round=i,order=pos,name=name,process_ns=elapsed,
                       load1_before=before,load1_after=after,
                       retries=p.stderr.count("retry after serial timeout"))
            print(json.dumps(rec),flush=True)
            if digest(dest)!=refs[case] or rec["output_sha256"]!=refs[case]:
                raise ValueError("wrong product on disk")
            dest.unlink()
            yield rec


def validate_measurements(r,case,prev,checks,version):
    """Common full-output, rounding and timer checks for the 512-square trials."""
    load_range(r)
    for part in r["tiles"]:
        dt=datetime.fromisoformat(part["utc"].replace("Z","+00:00"))
        if dt.tzinfo is None or prev and dt<=prev:
            raise ValueError("timestamp ordering")
        prev=dt
        stages=[part[t+"_ns"] for t in ("upload","command","download")]
        stamp = case,part.get("first_row",0),part["first_column"],part["m"],part["n"]
        stable = part["checksum"],part["different_from_rounded_fp64"],part["max_normalized_error"]
        if (part["version"]!=version or part["verified_elements"]!=part["m"]*part["n"] or
                part["verifier"]!="go-fp64" or checks.setdefault(stamp,stable)!=stable or
                not 0<=part["max_normalized_error"]<=(2e-5 if case=="normal" else 0) or
                not 0<=part["different_from_rounded_fp64"]<=part["verified_elements"] or
                not 0<part["returned_bytes"]<=part["output_bytes"] or
                min(stages)<=0 or sum(stages)>part["transfer_compute_ns"] or
                not 0<part["device_us"]*1000<=part["command_ns"]):
            raise ValueError("invalid device measurements")
    for field in ("verified_elements","returned_bytes","device_us","transfer_compute_ns"):
        if sum(t[field] for t in r["tiles"])!=r[field]:
            raise ValueError("incorrect aggregate")
    total=r["prepare_ns"]+r.get("layout_ns",0)+r["transfer_compute_ns"]
    if (not 0<total<=r["process_ns"] or r.get("layout_ns",1)<=0 or
            r["prepare_ns"]<sum(t["prepare_ns"] for t in r["tiles"]) or
            sum(t["different_from_rounded_fp64"] for t in r["tiles"])!=
                (242966 if case=="normal" else 0)):
        raise ValueError("invalid execution time")
    return prev,total


def analyze(records):
    frozen=json.loads(PLAN.read_text())
    plans={(r["case"],r["name"]):r for r in frozen}
    if len(plans)!=len(frozen) or len(plans)!=8:
        raise ValueError("missing or duplicate plan")
    refs=reference()
    prev=None
    by={}
    checks={}
    for r,key in zip(records,schedule(),strict=True):
        case,i,pos,name=key
        if ((r["case"],r["round"],r["order"],r["name"])!=key or r["retries"]<0 or
                describe(r,case,name)!=plans[case,name] or
                r["output_sha256"]!=refs[case] or r["verified_elements"]!=512*512 or
                r["returned_bytes"]!=(526336 if case=="diagonal" else 1<<20)):
            raise ValueError("trial sequence, payload, or output mismatch")
        prev,total=validate_measurements(r,case,prev,checks,28)
        by[case,i,name]=dict(r,total_ns=total,upload_ns=sum(t["upload_ns"] for t in r["tiles"]))
    for case in METHODS:
        for name,base in [*((x,"raw") for x in NAMES),("keep","fixed"),("keep","panels")]:
            rows=[by[case,i,name] for i in range(8)]
            pairs=[(by[case,i,base],r) for i,r in enumerate(rows)]
            ratios=[a["total_ns"]/b["total_ns"] for a,b in pairs]
            balanced=[sqrt(a*b) for a,b in zip(ratios[::2],ratios[1::2])]
            similar=[x for (a,b),x in zip(pairs,ratios) if not (a["retries"] or b["retries"]) and similar_load(a,b)]
            med=lambda field,div: median(r.get(field,0)/div for r in rows)
            plan=plans[case,name]
            yield dict(case=case,layout=name,base=base,rounds=len(rows),
                       retries=sum(r["retries"] for r in rows),requests=len(plan["tiles"]),
                       peak_bytes=plan["peak"],sent_bytes=plan["sent"],reused_bytes=plan["reused"],
                       returned_bytes=rows[0]["returned_bytes"],layout_ms=med("layout_ns",1e6),
                       prepare_ms=med("prepare_ns",1e6),upload_ms=med("upload_ns",1e6),
                       device_ms=med("device_us",1e3),total_ms=med("total_ns",1e6),
                       process_ms=med("process_ns",1e6),
                       paired_ratio=median(ratios),minimum=min(ratios),maximum=max(ratios),
                       balanced_ratio=median(balanced),similar_pairs=len(similar),
                       similar_ratio=median(similar) if similar else "",
                       device_ratio=median(a["device_us"]/b["device_us"] for a,b in pairs),
                       output_sha256=refs[case])


if __name__=="__main__":
    p=argparse.ArgumentParser(description=__doc__)
    p.add_argument("op",choices=("plan","run","audit"))
    p.add_argument("--client",default="build/fmctl")
    p.add_argument("--generator",default="build/fmfiles")
    p.add_argument("--record",type=Path,default=RAW)
    args=p.parse_args()
    if args.op=="plan":
        print(json.dumps(prepare(args.client,args.generator)[1],indent=2))
    elif args.op=="run":
        list(analyze(trial(args.client,args.generator)))
        print("PASS 64 verified 512-square products",file=sys.stderr)
    else:
        data=list(analyze(read_records(args.record)))
        out=csv.DictWriter(sys.stdout,fieldnames=list(data[0]),lineterminator="\n")
        out.writeheader()
        for r in data:
            out.writerow({k:f"{v:.6f}" if isinstance(v,float) else v for k,v in r.items()})
