"""Two-factor, in-place address experiment. Only 'run' opens a USB device.

bit 0 adds 8 bytes to the start of the request (24 byte header).
bit 1 adds 16 bytes to the start of the result (16 byte header).
The baseline and candidate run the same calculation in the same image.
"""
import argparse
import csv
from math import sqrt
from pathlib import Path
from statistics import median
import subprocess
import sys

from candidates import CASES, CODED, VFP, paths, read_checks, shapes_of
from controls import at, control, records

FULL = "128,255x257x259,512,768"
WORK = {
    "before": ("before", "packed", "128"),
    "diag-patch16": ("diagonal", "patch16-combined", FULL),
    "diag-row16": ("diagonal", "row16-combined", "512"),
    "diag-dense": ("diagonal", VFP, FULL),
    "diag-a": ("diagonal", "patch16", "512"),
    "diag-old": ("diagonal", "patch", "512"),
    "diag-dsp": ("diagonal", "dsp-slab", "512"),
    "normal-base": ("normal", VFP, "255x257x259,512"),
    "normal-vector": ("normal", CODED, "255x257x259,512"),
    "normal-panel": ("normal", "panel4", "512"),
    "normal-coded": ("normal", "panel4-24", "512"),
    "after": ("after", "packed", "128"),
}
INPUTS = Path("results/v27-inputs.csv")
OUTPUTS = Path("results/v27-candidates.csv")
PLAN = Path("results/v28-placement-inputs.csv")
PREFIX = "results/pi-v28-place"


def command(client, name):
    case, method, size = WORK[name]
    kind, seed, *_ = CASES[case]
    layout = [] if case in ("before","after") else ["-placement"]
    return [client, *layout, "-pmu", "-verify-log", "-kind", kind, "-seed", str(seed),
            "-span", "64", "-width", "32", "-shapes", size, "-only", method, "-rounds", "6", "bench"]


def shape(r):
    return tuple(int(r[key]) for key in ("m","k","n"))


def select(source, name, s):
    case, method, _ = WORK[name]
    prior, = [r for r in source if r["case"]==case and r["method"]==method and shape(r)==s]
    return prior


def labels(name):
    case, method, _ = WORK[name]
    return [method] if case in ("before","after") else [f"{method}@{i}" for i in range(4)]


def freeze(client):
    original = records(INPUTS)
    for name, (_, _, size) in WORK.items():
        p = subprocess.run(command(client,name)[:-1]+["bench-plan"], capture_output=True, check=True,text=True)
        rows = csv.DictReader(p.stdout.splitlines())
        expected = [(s,label) for s in shapes_of(size) for label in labels(name)]
        for r,(s,label) in zip(rows,expected,strict=True):
            prior = select(original,name,s)
            if r["method"]!=label or dict(r,method=prior["method"],case=prior["case"])!=prior:
                raise ValueError("input differs from v27")
            yield dict(name=name,**r)


def analyze(name, rows, log, frozen):
    case, _, size = WORK[name]
    kind, seed, *_ = CASES[case]
    expected = list(shapes_of(size))
    methods = labels(name)
    checks = read_checks(log,kind,seed)
    want = {(s,v) for s in expected for v in methods}
    locked = {(shape(r),r["method"]):r for r in frozen if r["name"]==name}
    if set(checks)!=want or set(locked)!=want or len(rows)!=len(want)*7:
        raise ValueError("missing or extra rounds, inputs or verified outputs")
    outputs, original = records(OUTPUTS), records(INPUTS)
    fields = ("kind","m","k","n","method","request_bytes","left_bytes","crc","reps")
    prev = None
    by = {}
    for r in rows:
        s, j, v = shape(r),int(r["round"]),r["method"]
        if ((s,v) not in want or j not in range(-1,6) or r["version"]!="28" or
                prev is not None and at(prev)>=at(r)):
            raise ValueError("unexpected shape, method, version or time")
        prev = r
        q = locked[s,v]
        if any(r[k]!=q[k] for k in fields):
            raise ValueError("input differs from plan")
        us = int(r["device_us"])
        if (not 0 < us <= int(r["roundtrip_us"]) or not 0<=float(r["max_error"])<=2e-5
                or int(r["reps"])!=1):
            raise ValueError("invalid time or numerical error")
        group = by.setdefault((s,j),{})
        if v in group or int(r["order"])!=len(group):
            raise ValueError("duplicate or missing trial")
        group[v]=r
        if j>=0 and (r["midr"]!="410fb767" or r["cache_type"]!="1d152152" or
                     int(r["overflow"]) or not 690<=int(r["cycles"])/us<=710 or
                     not 0<int(r["l1d_miss"])<=int(r["l1d_access"])):
            raise ValueError("bad counters, clock or processor")
    if list(by)!=[(s,j) for s in expected for j in range(-1,6)]:
        raise ValueError("wrong sequence")
    for s in expected:
        prior = select(outputs,name,s)
        prior_input = select(original,name,s)
        if list(by[s,-1])!=methods:
            raise ValueError("unverified placement")
        for j in range(6):
            group = by[s,j]
            if set(group)!=set(methods) or j%2 and list(group)!=list(by[s,j-1])[::-1]:
                raise ValueError("counterbalance mismatch")
        if len({checks[s,v]["checksum"] for v in methods})!=1:
            raise ValueError("checksum conflict")
        base=[by[s,j][methods[0]] for j in range(6)]
        for i,v in enumerate(methods):
            checked = checks[s,v]
            q = {k:value for k,value in locked[s,v].items() if k!="name"}
            if (dict(q,method=prior_input["method"],case=case)!=prior_input or
                    checked["sha256"]!=prior["output_sha256"] or
                    checked["different"]!=prior["different_from_rounded_fp64"] or
                    any(by[s,j][v]["max_error"]!=prior["max_error"] for j in range(-1,6))):
                raise ValueError("prior bytes or numerical verification differ")
            times = [by[s,j][v] for j in range(6)]
            med = lambda key: median(int(r[key]) for r in times)
            ratios = lambda k: [int(a[k])/int(b[k]) for a,b in zip(base,times)]
            t, c = ratios("device_us"),ratios("cycles")
            if any(abs(x/y-1)>.02 for x,y in zip(t,c)):
                raise ValueError("paired clock drift")
            balanced = [sqrt(x*y) for x,y in zip(t[::2],t[1::2])]
            yield dict(case=case,m=s[0],k=s[1],n=s[2],method=prior["method"],
                       placement=i if len(methods)>1 else "resident",rounds=len(times),
                       median_us=med("device_us"),paired_ratio=median(t),min_ratio=min(t),
                       max_ratio=max(t),balanced_ratio=median(balanced),cycle_ratio=median(c),
                       l1d_access=med("l1d_access"),l1d_miss=med("l1d_miss"),
                       miss_ratio=median(ratios("l1d_miss")),crc=q["crc"],
                       retries_in_job=log.count("retry after serial timeout"),
                       output_sha256=checked["sha256"])


def write(data):
    w=csv.DictWriter(sys.stdout,fieldnames=list(data[0]),lineterminator="\n")
    w.writeheader()
    for r in data:
        w.writerow({k:f"{v:.6f}" if isinstance(v,float) else v for k,v in r.items()})


def main():
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument("op",choices=("freeze","run","audit"))
    parser.add_argument("--client",default="build/fmctl-v28")
    parser.add_argument("--prefix",default=PREFIX)
    args=parser.parse_args()
    if args.op=="freeze":
        write(list(freeze(args.client)))
        return
    plan=records(PLAN)
    if args.op=="run":
        if Path(args.prefix).parent not in (Path("results"),Path("build")):
            parser.error("invalid destination")
        if any(p.exists() for name in WORK for p in paths(args.prefix,name)):
            parser.error("refusing to overwrite data")
        if plan!=list(freeze(args.client)):
            raise ValueError("registered input changed, USB has not been opened")
    out,ref=[],[]
    prev=None
    for name in WORK:
        path,log=paths(args.prefix,name)
        if args.op=="run":
            print(name,file=sys.stderr,flush=True)
            with path.open("x") as f,log.open("x") as e:
                subprocess.run(command(args.client,name),stdout=f,stderr=e,check=True)
        rows=records(path)
        out.extend(analyze(name,rows,log.read_text(),plan))
        if prev is not None and at(rows[0])<=prev:
            raise ValueError("case timestamps overlap")
        prev=at(rows[-1])
        if name in ("before","after"):
            ref.append(control(rows))
    (before,x),(after,y)=ref
    if before!=after:
        raise ValueError("reference changed")
    for label,u,v in zip(("us","cycles","L1D misses","cycles/us"),x,y):
        print(f"128 packed {label} {u:.3f} to {v:.3f} ({100*(v/u-1):+.4f}%)",file=sys.stderr)
    write(out)


if __name__=="__main__":
    main()
