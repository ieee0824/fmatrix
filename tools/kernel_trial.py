"""Measure only execution on the original Zero. No USB cost enters a ratio.

For each fixture, store every input once. Compare six timed invocations in
three random/reversed pairs after full verification of the warm-up products.
"""
import argparse
import csv
from dataclasses import dataclass
from math import sqrt
from pathlib import Path
import re
from statistics import median
import subprocess
import sys

from candidates import REF, VFP, check, match_plan, paths, read_checks, shapes_of
from controls import at, control, records
from place_effects import retries
from placement import shape, write
from ref_trial import STATUS as STATUS29

PATCH = ("patch", "patch16", "patch8", "patch16-combined", "patch8-combined")
DENSE = (VFP, "panel4", "dsp-slab")
MODES = {"packed":13, VFP:43, "panel4":50, "dsp-slab":21, "patch":11, "patch16":53,
         "patch16-combined":54, "patch8":55, "patch8-combined":56, "patch16-vector":57,
         "patch16-pipe":58, "patch8-scalar":59, "patch8-vector":60}
LEFT = {
    "before": REF,
    "diagonal": ("diagonal",2011,"128,255x257x259,512,768",DENSE+PATCH),
    "holdout": ("diagonal",3041,"513x768x385,1024x1024x512",DENSE+PATCH),
    "tall": ("diagonal",3041,"1024,2048x1024x512,4096x1024x192,8192x1024x96",PATCH),
    "depth": ("diagonal",3049,"2048x2048x256,4096x4096x96",PATCH),
    "deep": ("diagonal",3049,"8192x8192x24",("patch","patch16","patch16-combined")),
    "noisy": ("noisy",2017,"512",("patch16","patch16-combined")),
    "after": REF,
}


@dataclass(frozen=True)
class Trial:
    version: int
    label: str
    cases: dict
    status: re.Pattern

    @property
    def prefix(self):
        return f"results/pi-v{self.version}-{self.label}"

    @property
    def plan(self):
        return Path(f"results/v{self.version}-{self.label}-plan.csv")

    def command(self,client,name,offline):
        kind,seed,shapes,methods=self.cases[name]
        return [client,"-resident","-pmu","-verify-log","-kind",kind,"-seed",str(seed),
                "-span","64","-width","32","-shapes",shapes,"-only",",".join(methods),
                "-rounds","6","bench-plan" if offline else "bench"]


def freeze(trial,client):
    prior=records(Path("results/v29-reference-plan.csv"))+records(Path("results/v27-inputs.csv"))
    for name,(kind,seed,shapes,methods) in trial.cases.items():
        result=subprocess.run(trial.command(client,name,True),check=True,capture_output=True,text=True)
        if result.stderr:
            raise ValueError((name,result.stderr))
        data=list(csv.DictReader(result.stdout.splitlines()))
        planned={(s,v) for s in shapes_of(shapes) for v in methods}
        if not 1<=len(methods)<=8 or len(data)!=len(planned):
            raise ValueError("wrong number of methods or rows")
        for r in data:
            v,s=r["method"],shape(r)
            if ((s,v) not in planned or r["kind"]!=kind or int(r["seed"])!=seed or
                    int(r["mode"])!=MODES[v] or int(r["wire_k"])!=s[1] or
                    int(r["reps"])!=1 or int(r["request_bytes"])>0x7ffff8):
                raise ValueError((name,s,v,"shape or input"))
            planned.remove((s,v))
            ref=[p for p in prior if p["method"]==v and shape(p)==s and
                 p["seed"]==r["seed"] and r["kind"]==p["kind"]]
            if any(dict(r,case=p["case"])!=p for p in ref):
                raise ValueError("request bytes or CRC differ from prior run")
            if v in ("patch","patch16","patch8") and int(r["request_bytes"])-24-int(r["left_bytes"])!=4*s[1]*s[2]:
                raise ValueError("the raw right operand changed")
            yield dict(case=name,**r)
        if planned:
            raise ValueError(planned)


def validate(trial,name,rows,log,plan):
    statuses=[s for s in log.splitlines() if s.startswith("SD=")]
    if len(statuses)!=1 or not trial.status.fullmatch(statuses[0]):
        raise ValueError("unexpected device or image")
    match_plan(name,rows,plan)
    kind,seed,spec,methods=trial.cases[name]
    families=(methods,) if trial.label=="cache" else ()
    list(check(name,rows,log,cases=trial.cases,version=trial.version,families=families))
    verified=read_checks(log,kind,seed)
    if any(int(r["roundtrip_us"])<int(r["device_us"]) or
           kind=="diagonal" and float(r["max_error"])!=0 for r in rows):
        raise ValueError("invalid timer or incorrect integer result")
    # Connect new inputs to the corresponding independent v29 full-output
    # check. Earlier checks for another seed or method are not substituted.
    old=records(Path("results/v29-reference.csv"))
    inputs=records(Path("results/v29-reference-plan.csv"))
    for s in shapes_of(spec):
        match={r["case"] for r in inputs if shape(r)==s and r["kind"]==kind and int(r["seed"])==seed}
        ref={(r["sha256"],r["different"],r["max_error"]) for r in old
             if shape(r)==s and r["case"] in match}
        if len(ref)>1:
            raise ValueError("ambiguous prior result")
        for v in methods:
            item=verified[s,v]
            if "-panel" in v and not re.fullmatch("[a-f0-9]{8}",item.get("wire_checksum","")):
                raise ValueError("panel checksum missing")
            if ref and any((item["sha256"],item["different"],r["max_error"]) not in ref
                           for r in rows if shape(r)==s and r["method"]==v):
                raise ValueError((name,s,v,"prior full output differs"))
    return verified


def balanced(xs):
    return median(sqrt(x*y) for x,y in zip(xs[::2],xs[1::2],strict=True))


def summarize(trial,name,rows,log,plan):
    verified=validate(trial,name,rows,log,plan)
    bad=retries(rows,log,opcode=17)
    kind,seed,spec,methods=trial.cases[name]
    for s in shapes_of(spec):
        parts={(int(r["round"]),r["method"]):r for r in rows if int(r["round"])>=0 and shape(r)==s}
        kept=[j for j in range(6) if (s,j//2) not in bad]
        base=methods[0]
        for v in methods:
            item=verified[s,v]
            def series(field):
                return [int(parts[j,v][field]) for j in range(6)]
            def ratio(field):
                return [int(parts[j,base][field])/int(parts[j,v][field]) for j in range(6)]
            speed=ratio("device_us")
            measured=series("device_us")
            first=parts[0,v]
            left=int(first["left_bytes"])
            yield dict(case=name,kind=kind,seed=seed,m=s[0],k=s[1],n=s[2],method=v,base=base,
                       left=left,right=int(first["request_bytes"])-24-left,
                       median_us=median(measured),min_us=min(measured),max_us=max(measured),
                       paired=median(speed),balanced=balanced(speed),minimum=min(speed),maximum=max(speed),
                       median_cycles=median(series("cycles")),cycles_ratio=balanced(ratio("cycles")),
                       l1d_access=median(series("l1d_access")),l1d_miss=median(series("l1d_miss")),
                       kept_rounds=len(kept),clean_ratio=median(speed[j] for j in kept) if kept else "",
                       retries_job=log.count("retry after serial timeout"),
                       different=item["different"],max_error=first["max_error"],sha256=item["sha256"])


def execute(trial,op,client,prefix,resume):
    if op=="freeze":
        write(list(freeze(trial,client)))
        return
    plan=records(trial.plan)
    if op=="run":
        if Path(prefix).parent not in (Path("results"),Path("build")):
            raise ValueError("invalid output location")
        if not resume and any(p.exists() for name in trial.cases for p in paths(prefix,name)):
            raise ValueError("trial files already present")
        if list(freeze(trial,client))!=plan:
            raise ValueError("pre-registered plan differs")
    entries,ref=[],[]
    previous=None
    new=False
    for name in trial.cases:
        path,err=paths(prefix,name)
        if op=="run":
            if resume and not new and path.exists() and err.exists():
                print("rechecking completed",name,file=sys.stderr,flush=True)
            else:
                new=True
                print("start",name,file=sys.stderr,flush=True)
                with path.open("x") as out,err.open("x") as log:
                    subprocess.run(trial.command(client,name,False),stdout=out,stderr=log,check=True)
        data=records(path)
        entries.extend(summarize(trial,name,data,err.read_text(),plan))
        if previous is not None and previous>=at(data[0]):
            raise ValueError("time order")
        previous=at(data[-1])
        if name in ("before","after"):
            ref.append(control(data))
        if op=="run":
            print("verified",name,file=sys.stderr,flush=True)
    (a,x),(b,y)=ref
    if a!=b:
        raise ValueError("control changed")
    for metric,p,q in zip(("us","cycles","misses","cycles/us"),x,y,strict=True):
        print(f"control {metric} {p:.3f} to {q:.3f} ({100*(q/p-1):+.4f}%)",file=sys.stderr)
    write(entries)


LEFT29=Trial(29,"left",LEFT,STATUS29)


def main(trial):
    p=argparse.ArgumentParser(description=__doc__)
    p.add_argument("op",choices=("freeze","run","audit"))
    p.add_argument("--client",default=f"build/fmctl-v{trial.version}")
    p.add_argument("--prefix",default=trial.prefix)
    p.add_argument("--resume",action="store_true",help="verify earlier jobs and continue at the first absent job")
    args=p.parse_args()
    execute(trial,args.op,args.client,args.prefix,args.resume)


if __name__=="__main__":
    main(LEFT29)
