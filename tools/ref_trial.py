"""Cross the reference width with three ways of issuing the same VFP11 sums.

Only run uses a USB device. freeze constructs all inputs without sending them.
Inapplicable narrow requests are explicitly checked in the fallback cases.
"""
import argparse
import csv
from math import sqrt
from pathlib import Path
import re
from statistics import median
import subprocess
import sys

from candidates import check, match_plan, paths, read_checks, REF, shapes_of
from controls import at, control, records
from place_effects import retries
from placement import shape, write

LONG = ("patch16-combined", "patch16-vector", "patch16-pipe")
SHORT = ("patch8-scalar", "patch8-vector", "patch8-combined")
BOTH = LONG + SHORT
MODES = dict(zip(BOTH, (54,57,58,59,60,56),strict=True),packed=13)
WORK = {
    "before": REF,
    "diagonal": ("diagonal",2011,"128,255x257x259,512,768",BOTH),
    "noisy": ("noisy",2017,"512",LONG),
    "tail": ("diagonal",3041,"127x193x129",LONG),
    "holdout": ("diagonal",3041,"513x768x385,1024,2048x1024x512,4096x1024x192,8192x1024x96",BOTH),
    "depth": ("diagonal",3049,"2048x2048x256,4096x4096x96",BOTH),
    "deep": ("diagonal",3049,"8192x8192x24",LONG),
    "after": REF,
}
PLAN = Path("results/v29-reference-plan.csv")
PREFIX = "results/pi-v29-ref"
STATUS = re.compile(r"SD=1 slot=[01] generation=\d+ app=55840 CRC=a1c89f11 sd_error=00000000 USB=1")
OLD_OUTPUTS = Path("results/v27-candidates.csv")


def command(client, name, offline=False):
    kind, seed, spec, methods = WORK[name]
    # Include the unavailable choices offline to detect any change to the
    # group-width or exponent eligibility test before measuring.
    if offline and methods==LONG:
        methods = BOTH
    return [client,"-pmu","-verify-log","-kind",kind,"-seed",str(seed),"-span","64",
            "-width","32","-shapes",spec,"-only",",".join(methods),"-rounds","6",
            "bench-plan" if offline else "bench"]


def freeze(client):
    old = records(Path("results/v27-inputs.csv"))
    for name,(kind,seed,spec,methods) in WORK.items():
        result = subprocess.run(command(client,name,True),capture_output=True,text=True,check=True)
        if result.stderr.splitlines() != ([f"skip {spec} {v}: input does not fit format"
                                           for v in (SHORT[2],SHORT[0],SHORT[1])] if methods==LONG else []):
            raise ValueError((name,result.stderr))
        rows=list(csv.DictReader(result.stdout.splitlines()))
        for s in shapes_of(spec):
            group=[r for r in rows if shape(r)==s]
            if len(group)!=len(methods) or {r["method"] for r in group}!=set(methods):
                raise ValueError((name,s,"missing format"))
            for r in group:
                v=r["method"]
                if (r["kind"]!=kind or int(r["seed"])!=seed or int(r["mode"])!=MODES[v]
                        or int(r["wire_k"])!=s[1] or int(r["reps"])!=1):
                    raise ValueError("offline identity")
                if name in ("before","after","diagonal","noisy") and v==methods[0]:
                    if dict(case=name,**r) not in old:
                        raise ValueError("baseline changed")
            for family in (LONG,SHORT):
                if len({(r["request_bytes"],r["left_bytes"],r["crc"]) for r in group
                        if r["method"] in family})>1:
                    raise ValueError("request changed with instruction order")
            if methods==BOTH:
                a,b=([r for r in group if r["method"]==v][0] for v in (LONG[0],SHORT[0]))
                if not (0<int(a["left_bytes"])-int(b["left_bytes"])==
                        int(a["request_bytes"])-int(b["request_bytes"])):
                    raise ValueError("unexpected byte difference")
        if len(rows)!=len(list(shapes_of(spec)))*len(methods):
            raise ValueError("unexpected offline trial")
        for r in rows:
            yield dict(case=name,**r)


def validate(name,rows,log,plan):
    statuses=[s for s in log.splitlines() if s.startswith("SD=")]
    if len(statuses)!=1 or not STATUS.fullmatch(statuses[0]):
        raise ValueError("unexpected image")
    match_plan(name,rows,plan)
    list(check(name,rows,log,cases=WORK,version=29,families=(LONG,SHORT)))
    kind,seed,spec,methods=WORK[name]
    verified=read_checks(log,kind,seed)
    old=records(OLD_OUTPUTS)
    for r in rows:
        if int(r["roundtrip_us"])<int(r["device_us"]):
            raise ValueError("device time exceeds round trip")
        if kind=="diagonal" and float(r["max_error"])!=0:
            raise ValueError("inexact integer result")
    for s in shapes_of(spec):
        if name in ("before","after","diagonal","noisy"):
            expected,=[r for r in old if r["case"]==name and shape(r)==s and r["method"]==methods[0]]
            for v in methods:
                actual=verified[s,v]
                if (actual["sha256"]!=expected["output_sha256"] or
                        actual["different"]!=expected["different_from_rounded_fp64"] or any(
                        r["max_error"]!=expected["max_error"] for r in rows if shape(r)==s)):
                    raise ValueError("disagreement with earlier full product")
    return verified


def summary(name,rows,log,plan):
    verified=validate(name,rows,log,plan)
    bad=retries(rows,log,opcode=17)
    _,_,spec,methods=WORK[name]
    for s in shapes_of(spec):
        data={(int(r["round"]),r["method"]):r for r in rows if shape(r)==s and int(r["round"])>=0}
        kept=[j for j in range(6) if (s,j//2) not in bad]
        def ratios(key,a,b):
            return [int(data[j,a][key])/int(data[j,b][key]) for j in range(6)]
        def balanced(x):
            return median(sqrt(a*b) for a,b in zip(x[::2],x[1::2]))
        for v in methods:
            first=data[0,v]
            series=lambda field:median(int(data[j,v][field]) for j in range(6))
            speed=ratios("device_us",methods[0],v)
            miss=ratios("l1d_miss",methods[0],v)
            item=verified[s,v]
            yield dict(case=name,m=s[0],k=s[1],n=s[2],method=v,base=methods[0],
                       payload=int(first["request_bytes"])-24,left=int(first["left_bytes"]),
                       median_us=series("device_us"),median_cycles=series("cycles"),
                       ratio=median(speed),minimum=min(speed),maximum=max(speed),balanced=balanced(speed),
                       cycles_ratio=balanced(ratios("cycles",methods[0],v)),
                       l1d_access=series("l1d_access"),l1d_miss=series("l1d_miss"),
                       miss_change_pct=median((1/x-1)*100 for x in miss),
                       retries_job=log.count("retry after serial timeout"),kept_rounds=len(kept),
                       clean_ratio=median(speed[j] for j in kept) if kept else "",
                       different=item["different"],max_error=first["max_error"],sha256=item["sha256"])


def main():
    p=argparse.ArgumentParser(description=__doc__)
    p.add_argument("op",choices=("freeze","run","audit"))
    p.add_argument("--client",default="build/fmctl-v29")
    p.add_argument("--prefix",default=PREFIX)
    args=p.parse_args()
    if args.op=="freeze":
        write(list(freeze(args.client)))
        return
    plan=records(PLAN)
    if args.op=="run":
        if Path(args.prefix).parent not in (Path("results"),Path("build")):
            p.error("invalid path")
        if any(f.exists() for name in WORK for f in paths(args.prefix,name)):
            p.error("refusing to overwrite a trial")
        if list(freeze(args.client))!=plan:
            raise ValueError("registered plan mismatch")
    out,ref=[],[]
    previous=None
    for name in WORK:
        path,log=paths(args.prefix,name)
        if args.op=="run":
            print("start",name,file=sys.stderr,flush=True)
            with path.open("x") as f,log.open("x") as e:
                subprocess.run(command(args.client,name),stdout=f,stderr=e,check=True)
        rows=records(path)
        out.extend(summary(name,rows,log.read_text(),plan))
        if previous is not None and at(rows[0])<=previous:
            raise ValueError("time order")
        previous=at(rows[-1])
        if name in ("before","after"):
            ref.append(control(rows))
        if args.op=="run":
            print("verified",name,file=sys.stderr,flush=True)
    (before,x),(after,y)=ref
    if before!=after:
        raise ValueError("reference changed")
    for label,u,v in zip(("us","cycles","misses","cycles/us"),x,y):
        print(f"control {label} {u:.3f} to {v:.3f} ({100*(v/u-1):+.4f}%)",file=sys.stderr)
    write(out)


if __name__=="__main__":
    main()
