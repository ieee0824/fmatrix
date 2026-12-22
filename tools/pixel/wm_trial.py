"""Run and audit paired, resident W2 teacher-forced forward passes."""
import argparse
import csv
from dataclasses import dataclass
from datetime import datetime
from pathlib import Path
import re
import subprocess
import sys
from statistics import median

from audit import need, comparison
from reference import ROOT, MODELS, META
from trial import Series, REF

V44 = "SD=1 slot=0 generation=5 app=108884 CRC=6ba24ad9 sd_error=00000000 USB=1"
V40 = "SD=1 slot=0 generation=5 app=99892 CRC=271b1b79 sd_error=00000000 USB=1"
V42 = "SD=1 slot=0 generation=5 app=100244 CRC=29d39d72 sd_error=00000000 USB=1"
V43 = "SD=1 slot=0 generation=5 app=105108 CRC=e72a75f9 sd_error=00000000 USB=1"
V41 = "SD=1 slot=0 generation=5 app=100596 CRC=4d3b33e1 sd_error=00000000 USB=1"
V39 = "SD=1 slot=0 generation=5 app=94036 CRC=9712b4a1 sd_error=00000000 USB=1"
V38="SD=1 slot=0 generation=5 app=90772 CRC=ded8ea63 sd_error=00000000 USB=1"
V36="SD=1 slot=0 generation=5 app=88948 CRC=fe64eda2 sd_error=00000000 USB=1"
V33="SD=1 slot=0 generation=5 app=77576 CRC=8ad51f1e sd_error=00000000 USB=1"
BASE=("scalar/original","fp32/original","fp32","w8-dual/original","w8/original","w8","w4","mixed")
FULL=BASE[1:]+("w4g32",)
STAGES=("w8/original","w8/trim","w8/reuse","w8/pair","w8","w4/original","w4","w8g32")


def recipe(name):
    m=name.split("/")[0]
    return {"scalar":"fp32","fp32-nohint":"fp32","w8-pair":"w8","w8-dual":"w8","w4-pair":"w4"}.get(m,m)


@dataclass(frozen=True)
class WM:
    label:str
    methods:tuple
    steps:int
    rounds:int
    seed:int
    docs:int=1
    split:str="dev"
    start:int=0
    version:int=33
    status:str=V33
    phases:bool=False

    @property
    def client(self):
        return f"build/fmctl-v{self.version}"

    @property
    def directory(self):
        return Path("results/wm-"+self.label)

    @property
    def dump(self):
        return Path("build/wm-"+self.label)

    def cmd(self,offline=False,project=None):
        prefix=(project or ROOT.parent/"pi-llm")/"build/more-prose"/MODELS[self.split][0]
        args=[self.client,"-checkpoint",prefix,"-wm-input","tools/pixel/"+self.split+".txt",
              "-wm-steps",str(self.steps),"-wm-start",str(self.start),"-wm-docs",str(self.docs),
              "-only",",".join(self.methods),"-rounds",str(self.rounds),"-seed",str(self.seed)]
        if self.phases:
            args.append("-wm-phases")
        if offline:
            return args+["wm-bench-plan"]
        return args+["-pmu","-wm-oracle","build/pixel-"+self.split+"-strict",
                     "-wm-dump",self.dump,"wm-bench"]

    def ref(self):
        return Series("wm-"+self.label,self.client,self.version,self.status,self.split,self.rounds,{})

    def plans(self,project):
        c=self.ref()
        return {file:subprocess.run(args,check=True,text=True,capture_output=True).stdout for file,args in (
            ("plan",self.cmd(True,project)),("control-plan",c.command("before",True)))}

    def save(self,project):
        planned=self.plans(project)
        self.directory.mkdir()
        for file,s in planned.items():
            (self.directory/(file+".csv")).write_text(s)
        print(self.label,self.steps,self.rounds,len(self.methods),self.docs)

    def run(self,project):
        for name,s in self.plans(project).items():
            need(s==(self.directory/(name+".csv")).read_text(),"plan changed before run")
        need(not self.dump.exists(),"reserved dump exists")
        for tag in ("before","samples","after"):
            st=subprocess.run([self.client,"status"],capture_output=True,text=True,check=True)
            need(st.stderr.strip()==self.status,"board state")
            print("start",tag,file=sys.stderr,flush=True)
            args=self.cmd(False,project) if tag=="samples" else self.ref().command(tag,False)
            with (self.directory/(tag+".csv")).open("x") as out,(self.directory/(tag+".log")).open("x") as log:
                subprocess.run(args,stdout=out,stderr=log,check=True)
            print("done",tag,file=sys.stderr,flush=True)

    def records(self,name):
        with (self.directory/(name+".csv")).open() as f:
            return list(csv.DictReader(f))

    def log(self,name):
        lines=(self.directory/(name+".log")).read_text().splitlines()
        need(lines[0]==self.status and all("retry after serial timeout" in s or s.startswith("verified ") for s in lines[1:]),"unexpected board log")
        return sum("retry after serial timeout" in s for s in lines)

    def audit(self, minus_retry_pair=False):
        suffix = "" if self.steps == 64 else "-prefixes"
        oracle = {}
        sources = [""] + (["-fit"] if self.version>=38 else [])
        if any(recipe(v).startswith("w6") for v in self.methods):
            sources.append("-six")
        for extra in sources:
            with Path(f"results/pixel-{self.split}{extra}-strict{suffix}.csv").open() as f:
                for row in csv.DictReader(f):
                    key = int(row["doc"]), row["recipe"]
                    if int(row["steps"]) == self.steps:
                        need(row["split"] == self.split and key not in oracle, "duplicate oracle")
                        oracle[key] = row
        ctrl=self.records("control-plan")
        need(len(ctrl)==1 and ctrl[0]["method"]=="packed" and ctrl[0]["crc"]=="9b8f9f91","control plan")
        start=finish=None
        readings=[]
        for tag in ("before","after"):
            rows=self.records(tag)
            need(len(rows)==self.rounds+1 and [int(r["round"]) for r in rows]==list(range(-1,self.rounds)),"control count")
            for r in rows:
                need(all(ctrl[0][k]==r[k] for k in ("kind","m","k","n","method","reps","crc"))
                     and int(r["version"])==self.version,"control changed")
                if int(r["round"])>=0:self.pmu(r)
            need("sha256=a5fd09c84b015e914dce22d1e2b52c84bf452cdb78a861f616dfefa83af54d4d" in (self.directory/(tag+".log")).read_text(),"control output")
            readings.append(median([int(r["device_us"]) for r in rows[1:]]))
            if tag=="before":start=stamp(rows[-1])
            else:finish=stamp(rows[0])
        drift=readings[1]/readings[0]-1
        need(abs(drift)<=.02,"control drift")
        retries=sum(self.log(n) for n in ("before","samples","after"))
        print(f"128 packed {readings[0]:.3f} to {readings[1]:.3f} us ({100*drift:+.4f}%), retries={retries}",file=sys.stderr)
        plan=self.records("plan")
        expected=[(doc,name) for doc in range(self.start,self.start+self.docs) for name in self.methods]
        need([(int(r["doc"]),r["profile"]) for r in plan]==expected,"plan order")
        bykey={(int(r["doc"]),r["profile"]):r for r in plan}
        rows=self.records("samples")
        count=len(self.methods)
        need(len(rows)==len(plan)*(self.rounds+1),"incomplete benchmark")
        all_times={k:[] for k in expected}
        order={}
        hashes={}
        last=start
        for i,r in enumerate(rows):
            doc,rest=divmod(i,(1+self.rounds)*count)
            doc+=self.start
            rnd,pos=divmod(rest,count)
            rnd-=1
            name=r["profile"]
            key=doc,name
            t=stamp(r)
            need(last<t<finish and int(r["round"])==rnd and int(r["order"])==pos and int(r["doc"])==doc,"time/order")
            last=t
            p=bykey[key]
            need(int(r["steps"])==self.steps and int(r["version"])==self.version and
                 r["oracle"]=="true" and int(r["device_us"])>0 and int(p["seed"])==self.seed and int(p["rounds"])==self.rounds
                 and p["model_sha256"]==MODELS[self.split][1] and p["metadata_sha256"]==META
                 and all(r[k]==p[k] for k in ("weight_bytes","steps","request_sha256")),"wrong model or length")
            group=order.setdefault((doc,rnd),[])
            need(name not in group,"duplicate method")
            group.append(name)
            if self.phases:
                need(all(k in r for k in PHASE_FIELDS), "no phase values")
                if rnd==-1:
                    need(not any(r[k] for k in PHASE_FIELDS), "warm-up phase values")
                else:
                    need(all(int(r[k])>=0 for k in PHASE_FIELDS) and
                         sum(int(r[k]) for k in PHASE_FIELDS)==int(r["device_us"]), "stage sum")
            else:
                need(not any(k in r for k in PHASE_FIELDS), "unexpected instrumentation")
            output=r["logits_sha256"]
            ref = oracle[doc,recipe(name)]
            need(ref["logits_sha256"] == output and ref["bytes"] == r["weight_bytes"],
                 "wrong reference output or storage")
            need(re.fullmatch("[0-9a-f]{64}",output) and hashes.setdefault((doc,recipe(name)),output)==output,"score drift")
            if rnd==-1:
                need(not any(r[k] for k in ("cycles","midr","l1d_access","overflow")),"warm-up PMU")
            else:
                self.pmu(r)
                all_times[key].append(r)
        for doc,_ in expected[::count]:
            for j in range(0,self.rounds,2):
                need(order[doc,j]==order[doc,j+1][::-1],"unbalanced order")
        if minus_retry_pair:
            excluded=self.retry_pairs(rows)
            for (doc,name),v in all_times.items():
                retained=[r for r in v if int(r["round"]) not in excluded[doc]]
                need(len(retained)>=2,"insufficient clean pairs")
                all_times[doc,name]=retained
            for doc,rounds in sorted(excluded.items()):
                if rounds:
                    print(f"doc {doc} excluded rounds {sorted(rounds)}",file=sys.stderr)
        out=csv.writer(sys.stdout,lineterminator="\n")
        out.writerow("doc steps profile bytes base rounds device_ms ms_step min_ms_step max_ms_step steps_per_s paired balanced min_pair max_pair cycles_step l1d_step miss_step mhz logits_sha256".split())
        for key in expected:
            d,name=key
            records=all_times[key]
            base=self.methods[0]
            us=lambda rows:[int(r["device_us"]) for r in rows]
            t=us(records)
            stats=(median(t)/1000,median(t)/(1000*self.steps),min(t)/(1000*self.steps),max(t)/(1000*self.steps),self.steps*1e6/median(t),
                   *comparison(us(all_times[d,base]),t),
                   *(median([int(r[k]) for r in records])/self.steps for k in ("cycles","l1d_access","l1d_miss")),
                   median([int(r["cycles"])/int(r["device_us"]) for r in records]))
            out.writerow([d,self.steps,name,bykey[key]["weight_bytes"],base,len(t),*("%.6f"%v for v in stats),hashes[d,recipe(name)]])
        print(f"{len(plan)*self.steps*4352} logits verified, {sum(len(v) for v in all_times.values())*self.steps} timed steps",file=sys.stderr)

    def retry_pairs(self,rows):
        # Resolve the timestamp to the completed request and require the
        # expected resident slot. A warm-up or upload has no timed pair.
        excluded={d:set() for d in range(self.start,self.start+self.docs)}
        for line in (self.directory/"samples.log").read_text().splitlines():
            if "retry after serial timeout" not in line:
                continue
            when,op=line.split(" +0000 UTC retry after serial timeout, op ")
            request,slot=map(int,op.split(" index "))
            need(request in (16,17) and 0<=slot<len(self.methods),"unknown WM retry")
            if request==16:
                continue
            t=datetime.fromisoformat(when+"+00:00")
            r=next((row for row in rows if stamp(row)>t),None)
            need(r is not None and self.methods[slot]==r["profile"], "unmatched W2 retry")
            rnd=int(r["round"])
            if rnd>=0:
                excluded[int(r["doc"])].update((rnd&~1,rnd|1))
        return excluded

    @staticmethod
    def pmu(r):
        need(r["midr"]=="410fb767" and r["cache_type"]=="1d152152" and r["overflow"]=="0"
             and 0<=int(r["l1d_miss"])<=int(r["l1d_access"]) and
             693<=int(r["cycles"])/int(r["device_us"])<=707,"invalid CPU, PMU overflow or drift")


def stamp(row):
    return datetime.fromisoformat(row["utc"].replace("Z","+00:00"))


PHASE_FIELDS="other pool query qk softmax pv att_output norm up_gate silu down head choose".split()
DUO=("w6-16/shared+twice","w6-16/shared+literal","w6-16/shared+duo","w6-16/shared+literalduo","w4-16/shared+stream","w4-16/shared+line","w8-16/shared+wide","w6-fit16/shared+duo")
MATH=("w8-16/shared+wide","w8-16/quartic+wide","w8-16/reciprocal+wide","w8-16/math+wide","w8-16/mathfull+wide","w6-16/math+duo","w4-16/math+line","fp32/math")
COMBINE=("w8-16/decode","w8-16/wide","w8-16/routed+wide","w8-16/shared+wide","w4-16/shared+stream","w6-16/shared","w6-16/shared+twice","fp32/shared")
SIX=("w8-16/decode","w8-16/wide","w4-16/stream","w6-16/linear","w6-16/decode","w6-16/twice","w6-fit16/decode","w6-fit16/shared")
CACHE=tuple("w8-16/"+name for name in ("decode","front","route","half","routed","shared"))+("fp32/shared","w4-fit16/shared")
STREAM=("w8/decode","w8/stream","w8-16/decode","w8-16/stream","w8-16/wide","w4/decode","w4/stream","w4-16/stream")
FIT=tuple(x+"/decode" for x in ("fp32","w8","w8-16","w8-fit16","w4","w4-fit","w4-fit16","w4g32-fit"))
TRACK=("w8","w8/table","w8/tiles","w8/both","w8/tail","w8/decode","fp32/decode","w4/decode")

EXPERIMENTS={t.label:t for t in (WM("early",BASE,8,6,7101),WM("length",FULL,64,6,7103),
                                   WM("stages",STAGES,32,8,7109),
                                   WM("cost8",TRACK,8,6,7321,version=36,status=V36),
                                   WM("cost64",TRACK,64,6,7327,version=36,status=V36),
                                   WM("fit64",FIT,64,6,7403,version=38,status=V38),
                                   WM("stream",STREAM,64,6,9013,version=39,status=V39),
                                   WM("cache8",CACHE,8,6,9113,version=40,status=V40),
                                   WM("cache64",CACHE,64,6,9121,version=40,status=V40),
                                   WM("six",SIX,64,6,9199,version=41,status=V41),
                                   WM("six32",SIX,32,6,9221,version=41,status=V41),
                                   WM("six64",SIX[:3]+SIX[4:],64,6,9227,version=41,status=V41),
                                   WM("duo",DUO,64,6,9367,version=43,status=V43),
                                   WM("math",MATH,64,6,9383,version=44,status=V44),
                                   WM("mstage",MATH,64,6,9383,version=44,status=V44,phases=True),
                                   WM("math8",MATH,8,6,9391,version=44,status=V44),
                                   WM("combine",COMBINE,64,6,9253,version=42,status=V42),
                                   WM("phases",COMBINE,64,6,9253,version=42,status=V42,phases=True),
                                   WM("phase8",COMBINE,8,6,9251,version=42,status=V42,phases=True))}


if __name__=="__main__":
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument("experiment",choices=EXPERIMENTS)
    parser.add_argument("action",choices=("plan","run","audit"))
    parser.add_argument("--project",type=Path)
    parser.add_argument("--minus-retry-pair",action="store_true")
    a=parser.parse_args()
    s=EXPERIMENTS[a.experiment]
    if a.action=="plan":s.save(a.project)
    elif a.action=="run":s.run(a.project)
    else:s.audit(a.minus_retry_pair)
