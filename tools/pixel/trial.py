"""Paired on-board measurements. Workstation and link times never enter ratios."""
import argparse
import csv
from dataclasses import dataclass
from hashlib import sha256
from io import StringIO
import os
from pathlib import Path
import subprocess
import sys

V43 = "SD=1 slot=0 generation=5 app=105108 CRC=e72a75f9 sd_error=00000000 USB=1"
V41 = "SD=1 slot=0 generation=5 app=100596 CRC=4d3b33e1 sd_error=00000000 USB=1"
V39 = "SD=1 slot=0 generation=5 app=94036 CRC=9712b4a1 sd_error=00000000 USB=1"
V38 = "SD=1 slot=0 generation=5 app=90772 CRC=ded8ea63 sd_error=00000000 USB=1"
V37 = "SD=1 slot=0 generation=5 app=90004 CRC=7e83cc9f sd_error=00000000 USB=1"
V35 = "SD=1 slot=0 generation=5 app=84064 CRC=51e4fccd sd_error=00000000 USB=1"
V34 = "SD=1 slot=0 generation=5 app=80720 CRC=ce6cff2e sd_error=00000000 USB=1"
V29 = "SD=1 slot=0 generation=5 app=55840 CRC=a1c89f11 sd_error=00000000 USB=1"
V32 = "SD=1 slot=0 generation=5 app=62504 CRC=37e5087e sd_error=00000000 USB=1"
FP32 = ("panel4","ijk","gemv8","gemv8-pld","gemv16","gemv8-scalar","w8-pair","w4-pair")
INTEGER = ("w8-dual","w8-scalar","w8-pair","w8-pld","w4-scalar","w4-pair","w4-pld","w4g32")
REF = ("packed",)
BASE = ("ijk","ikj","vfp","packed","vector4-w32h128","panel4","panel4-24","adaptive24")
TRAIN = ("vfp","packed","vector4-w32h128","panel4","panel4-24","adaptive24")
DECODE = ("q","up","down","head","kv","gate","out","both")
SMALL = ("scores","context")
FF = ("q256","q384","up256","up384","down256","down384")
VOCAB = ("head512","head768")
BASES = {**dict.fromkeys(DECODE+SMALL,BASE),
         **dict.fromkeys(FF,TRAIN), **dict.fromkeys(VOCAB,TRAIN[:5])}


@dataclass(frozen=True)
class Series:
    name: str
    client: str
    version: int
    status: str
    split: str
    rounds: int
    cases: dict
    target: int = 4000000
    seed: int = 4270
    ordered: bool = False

    def paths(self, tag):
        base = Path("results") / self.name
        return tuple(base/(tag+"."+ext) for ext in ("csv","log"))

    def inputs(self):
        out = {}
        for group in ("pixel", "gradient"):
            meta = Path(f"results/{group}-{self.split}-inputs.log")
            if meta.is_file():
                for r in csv.DictReader(meta.read_text().splitlines()[2:]):
                    if r["case"] in out:
                        raise ValueError("duplicate input")
                    out[r["case"]] = dict(r,group=group)
        return out

    def parameters(self):
        return {"before":REF, **self.cases, "after":REF}

    def command(self,tag,plan):
        methods = self.parameters()[tag]
        cmd = [self.client, "-resident","-pmu","-verify-log","-rounds",str(self.rounds),
               "-only",",".join(methods)]
        if tag in ("before","after"):
            cmd += ["-kind","random","-seed","2111","-shapes","128"]
        else:
            if self.ordered:
                cmd.append("-verify-ordered")
            row = self.inputs()[tag]
            s = [int(row[k]) for k in "mkn"]
            count = s[0]*s[1]*s[2]
            cmd += ["-kind","files","-seed",str(self.seed+list(self.cases).index(tag)),
                    "-shapes","x".join(map(str,s)),"-bench-reps",str(min(10000,max(1,self.target//count)))]
            if 24+4*(s[0]+s[2])*s[1]>0x7ffff8:
                if self.version<35 or len(methods)>4:
                    raise ValueError("need a double slot")
                cmd += ["-resident16"]
            for side in "ab":
                p = Path(f"build/{row['group']}-{self.split}")/(tag+"."+side)
                if sha256(p.read_bytes()).hexdigest()!=row[side+"_sha256"]:
                    raise ValueError(f"changed {tag} {side}")
                cmd.extend(["-"+side,str(p)])
        return cmd+["bench-plan" if plan else "bench"]

    def plan(self):
        out=StringIO()
        writer=csv.writer(out,lineterminator="\n")
        for i,(tag,methods) in enumerate(self.parameters().items()):
            result=subprocess.run(self.command(tag,True),check=True,text=True,capture_output=True)
            if result.stderr:
                raise ValueError(result.stderr)
            rows=list(csv.reader(result.stdout.splitlines()))
            if i==0:
                writer.writerow(["case","rounds","version"]+rows[0])
            if set(r[5] for r in rows[1:])!=set(methods) or len(rows)!=len(methods)+1:
                raise ValueError("missing method in "+tag)
            for row in rows[1:]:
                writer.writerow([tag,self.rounds,self.version]+row)
        return out.getvalue()

    def run(self,resume):
        path=self.paths("plan")[0]
        if self.plan()!=path.read_text():
            raise ValueError("plan changed")
        if not resume and any(p.exists() for tag in self.parameters() for p in self.paths(tag)):
            raise ValueError("existing result")
        for tag in self.parameters():
            a,b=self.paths(tag)
            if resume and a.exists() and b.exists():
                from audit import check_case
                check_case(self,tag)
                continue
            st=subprocess.run([self.client,"status"],text=True,check=True,capture_output=True)
            if st.stderr.strip()!=self.status or st.stdout:
                raise ValueError("unexpected board identity or version")
            print("start",tag,flush=True,file=sys.stderr)
            with a.open("x") as samples, b.open("x") as log:
                print(self.status,file=log,flush=True)
                subprocess.run(self.command(tag,False),check=True,stdout=samples,stderr=log)
            print("complete",tag,flush=True,file=sys.stderr)


TUNE = SMALL + ("q384","up256","down256")
BATCH_VARIANTS = {
    "depth": ("panel4","vector4-w32h128","full4-w4","full4-w8","full4-w16","full4-w24","full4-w32","long4-w24"),
    "hints": ("panel4","full4-p4","full4-p8","full4-p16","full4-p24","full4-p32","long4-p8","long4-p24"),
    "lanes": ("panel4","vector4-w32h128","rows8-w8","rows8-w16","rows8-w32","rows8-p8","rows8-p16","rows8-p32"),
    "rows": ("panel4","rows4-w8","rows4-w24","rows4-p8","rows4-p24","long4-w8","full4-w8","full4-w24"),
    "sides": ("panel4","full4-w8","full4-p24","full4-x8","full4-x24","full4-b8","full4-b24","full4-p8"),
}

HEAD_DEPTH = ("panel4","vector4-w32h128","full4-w24","full4-p16","full4-p24","full4-p32","rows4-p24")

DEEP = ("down256","down384","dw-up256","dw-up384","dw-down384")
SLAB1 = ("panel4","full4-p32","slab-d64-w24","slab-d64-w32","slab-d64-w40","slab-d80-w16","slab-d80-w24","slab-d80-w32")
SLAB2 = ("panel4","slab-d96-w16","slab-d96-w24","slab-d96-w32","slab-d128-w16","slab-d128-w24","slab-d160-w16","slab-d48-w40")
WIRING = ("panel4","vector4-w32h128","slab-d32-w64","slab-d80-w24","weight-d64-w32","weight-d80-w24","unpacked-d64-w32","unpacked-d80-w24")
SHORT = ("panel4","vector4-w32h128","full4-p24","full4-p32","weight-d96-w24","weight-d96-w32","unpacked-d96-w24","unpacked-d96-w32")
SHORTS = SMALL+("up256","up384","q256","q384")
V_WIRING = ("panel4","vector4-w32h128","full4-p32","weight-d96-w32","unpacked-d96-w32")
D80 = ("panel4","vector4-w32h128","slab-d80-w24","weight-d80-w24","unpacked-d80-w24","slab-d96-w32")
D96 = ("panel4","vector4-w32h128","full4-p24","full4-p32","weight-d96-w24","unpacked-d96-w24")
GRADS = {side+"-"+tag:(D96 if side=="dx" and not tag.startswith("up") else D80)
         for side in ("dx","dw") for tag in FF}
BIGGRADS = {side+"-"+tag:("panel4","vector4-w32h128","slab-d80-w24",
                           "weight-d80-w24" if side=="dx" else "unpacked-d80-w24")
            for side in ("dx","dw") for tag in VOCAB}
def blocks(depth, heights):
    return tuple(f"block-d{depth}-h{h}" for h in heights)


B96 = ("full4-p32","weight-d96-w32")+blocks(96,(32,64,96,128,192,"copy128"))
B80 = ("slab-d80-w24","weight-d80-w24")+blocks(80,(32,64,96,128,192,"copy128"))
BOTH = {**dict.fromkeys(("q384","up256","up384"),B96),**dict.fromkeys(("down256","dw-up384"),B80)}
MORE = {k:(v[0],)+blocks(96 if v==B96 else 80,(96,128,192,256,384)) for k,v in BOTH.items()}
ORDER_CASES=("dx-head512","dx-head768")
SUM_DEPTH=("sum64","sum80","sum96","sum128")
SUM_FORMAT=("sum80","sum80-weight","sum80-raw","sum96-weight")
A16=("w8-pld","w8-a16","w4-pld","w4-a16","gemv8-pld")
STREAM8=("w8-pld","w8-stream","w8-a16","w8-stream16","w8-wide16")
STREAM4=("w4-pld","w4-stream","w4-a16","w4-stream16","w8-stream16")
SIXPAIR=("w6-twice","w6-literal","w6-paired","w6-literal-pair","w8-wide16","w4-stream16","w4-line16")
SIX=("w6-linear","w6-scalar","w6-direct","w6-pld","w6-twice","w8-wide16","w4-stream16")
SERIES = {
    "pair6":Series("pixel-pair6","build/fmctl-v43",43,V43,"dev",8,dict.fromkeys(DECODE,SIXPAIR),10000000,9361),
    "six":Series("pixel-six","build/fmctl-v41",41,V41,"dev",8,dict.fromkeys(DECODE,SIX),10000000,9191),
    "stream8":Series("pixel-stream8","build/fmctl-v39",39,V39,"dev",8,dict.fromkeys(DECODE,STREAM8),10000000,9011),
    "stream4":Series("pixel-stream4","build/fmctl-v39",39,V39,"dev",8,dict.fromkeys(DECODE,STREAM4),10000000,9023),
    "sum":Series("pixel-sum","build/fmctl-v38",38,V38,"dev",6,dict.fromkeys(ORDER_CASES,SUM_DEPTH),6000000,8823),
    "sumform":Series("pixel-sumform","build/fmctl-v38",38,V38,"dev",6,dict.fromkeys(ORDER_CASES,SUM_FORMAT),6000000,8831),
    "a16":Series("pixel-a16","build/fmctl-v38",38,V38,"dev",8,dict.fromkeys(DECODE,A16),10000000,8841),
    "block":Series("pixel-block","build/fmctl-v37",37,V37,"dev",6,BOTH,6000000,8701),
    "more":Series("pixel-more","build/fmctl-v37",37,V37,"dev",6,MORE,6000000,8721),
    "bhead":Series("pixel-bhead","build/fmctl-v37",37,V37,"dev",6,
                   {"head512":B96,"head768":B96[:2]+blocks(96,(64,128,192,256,384,"copy128"))},6000000,8751),
    "grad":Series("pixel-grad","build/fmctl-v35",35,V35,"dev",6,GRADS,6000000,8509),
    "dwhead":Series("pixel-dwhead","build/fmctl-v35",35,V35,"dev",6,
                    {k:v for k,v in BIGGRADS.items() if k.startswith("dw-")},6000000,8541),
    "dxtrace":Series("pixel-dxtrace","build/fmctl-order",35,V35,"dev",6,
                     {k:v for k,v in BIGGRADS.items() if k.startswith("dx-")},6000000,8539,ordered=True),
    "outgrad":Series("pixel-outgrad","build/fmctl-v35",35,V35,"dev",6,BIGGRADS,6000000,8539),
    **{label:Series("pixel-"+label,"build/fmctl-v35",35,V35,"dev",6,
                    dict.fromkeys(cases,methods),6000000,8300+i*20)
       for i,(label,cases,methods) in enumerate((
            ("slab1",DEEP,SLAB1),("slab2",DEEP,SLAB2),("wiring",DEEP,WIRING),
            ("short",SHORTS,SHORT),("outpack",VOCAB,V_WIRING)))},
    "output":Series("pixel-output","build/fmctl-v34",34,V34,"dev",6,
                    dict.fromkeys(VOCAB,HEAD_DEPTH),6000000,8211),
    **{label:Series("pixel-"+label,"build/fmctl-v34",34,V34,"dev",6,
                    dict.fromkeys(TUNE,methods),6000000,8100+i*20)
       for i,(label,methods) in enumerate(BATCH_VARIANTS.items())},
    "mv":Series("pixel-mv","build/fmctl-v32",32,V32,"dev",8,
                {**dict.fromkeys(DECODE,FP32),"up256":TRAIN},10000000,5200),
    "int":Series("pixel-int","build/fmctl-v32",32,V32,"dev",8,
                 dict.fromkeys(DECODE,INTEGER),10000000,5280),
    "ref":Series("pixel-ref","build/fmctl-ref",29,V29,"dev",6,BASES),
}

def main():
    os.environ["GOMAXPROCS"]="1"
    ap=argparse.ArgumentParser(description=__doc__)
    ap.add_argument("series",choices=SERIES)
    ap.add_argument("command",choices=("plan","run","audit"))
    ap.add_argument("--resume",action="store_true")
    ap.add_argument("--minus-retry-pair",action="store_true")
    args=ap.parse_args()
    s=SERIES[args.series]
    if args.command=="plan":
        path=s.paths("plan")[0]
        path.parent.mkdir(exist_ok=True)
        plan=s.plan()
        with path.open("x") as f:
            f.write(plan)
        print(len(plan.splitlines())-1, "conditions", path)
    elif args.command=="run":
        s.run(args.resume)
    else:
        from audit import report
        report(s,args.minus_retry_pair)


if __name__=="__main__":
    main()
