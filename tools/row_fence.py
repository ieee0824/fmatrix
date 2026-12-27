"""Exact price shortcuts through digit blocks and short difference chains."""
import csv
import io
import subprocess
from argparse import ArgumentParser

from armprobe.report import require
from row_compact import read
from row_order import output
import row_priced as base
import row_recovery
import row_translate as raw

ROOT = base.ROOT/"fence"
CONTROLS = ("dense","direct-or-csr","lut4","lut8","work","pair","blend","prefix","probe8","price2")
MODES = ("steps","fence8","fence")
NAMES = CONTROLS+MODES
PAIRS = [(a,b) for j,a in enumerate(NAMES) for b in NAMES[:j]]
PRIMARY = " ".join(a+"/"+b for a,b in PAIRS if a in MODES)


def prepare(check):
    args=["go","run","./tools/translatecheck","--fence"]
    args.extend(str(raw.FIXTURES/(name+".pmm1")) for name in base.archive(True))
    p=subprocess.run(args,cwd=raw.REPO,text=True,stdout=subprocess.PIPE,check=True)
    output(ROOT/"profiles.csv",csv.DictReader(io.StringIO(p.stdout)),check)


def archive(write=False):
    refs=base.archive(write)
    rows=read(ROOT/"profiles.csv")
    profiles={(p["case"],p["method"]):p for p in rows}
    require(len(rows)==len(profiles)==92*len(MODES),"fence profile count")
    for name,r in refs.items():
        m,k=int(r["m"]),int(r["k"])
        for method in MODES:
            p=profiles[name,method]
            r[method]=p
            path=p["path"]
            require(path in ("steps","links","suffix"),"unknown search")
            def fields(*keys):
                return tuple(int(p[v]) for v in keys)
            cost=fields("left_B","adds")
            lower=fields("lower_B","lower_adds")
            target=r["probe8" if method=="fence8" and path=="suffix" else "price2"]
            require(cost==(int(target["left_B"]),int(target["adds"])) and
                    lower==(int(target["lower_B"]),int(target["lower_adds"])),name+" "+method+" cost")
            rec,lit,alt,adds,nread,sz=fields("records","literals","alternating","adds","reads","left_B")
            require(0<=alt<=rec-lit and 0<=lit<=rec<=m and nread+lit==m and adds>=nread
                    and sz==rec+5*(rec-lit)+alt+adds-nread and int(p["work_B"])==0,"price stream")
            digits,blocks,tests,parents,extensions,hits=fields("digits","blocks","tests","parents","extensions","hits")
            require(0<=parents+extensions+hits<=tests<=24*m+1,"fence limit")
            if path=="steps":
                require(0<=digits<blocks<=k+1 and blocks<=rec<=4*blocks and tests==0,"digit chain")
            else:
                require(digits==blocks==0,"failed recognition")
            if path=="suffix":
                require(tests==(0 if method=="steps" else 24*m+1) and
                        all(p[v]==target[v] for v in target if v!="method"),"different fallback")
            else:
                require(fields("inspected","capped")== (0,0) and lower==cost,"unexpected suffix scan")
            if method=="steps":
                require(path!="links","unexpected links")
            else:
                require((path=="steps")==(r["steps"]["path"]=="steps"),"digit disagreement")
        require(all(r["fence"][v]==r["fence8"][v] for v in
                    ("path","tests","parents","extensions","hits")),"unequal budgets")
    return refs


def costs(r):
    bank=base.costs(r)
    d={x:bank[x] for x in CONTROLS}
    d.update({x:(int(r[x]["left_B"]),0) for x in MODES})
    return d


def cap(label,r):
    if label.removeprefix("setup-") not in MODES:
        return base.cap(label,r)
    return max(1,min(2048,(24<<20)//(1536*int(r["m"])+(128<<10))))


def check_plans(refs,plans,setup=False):
    require(refs.keys()==plans.keys(),"fence roster")
    for name,r in refs.items():
        wanted={("setup-" if setup else "")+x:v for x,v in costs(r).items()}
        require(wanted==plans[name],f"{name}: {plans[name]} != {wanted}")


class Pack:
    NAMES=tuple("setup-"+v for v in NAMES)
    PAIRS=[("setup-"+a,"setup-"+b) for a,b in PAIRS]

    @staticmethod
    def check_plans(refs,plans):
        check_plans(refs,plans,True)


if __name__=="__main__":
    ap=ArgumentParser(description=__doc__)
    ap.add_argument("--prepare",action="store_true")
    ap.add_argument("--check",action="store_true")
    ap.add_argument("--recovery",action="store_true")
    args=ap.parse_args()
    if args.prepare:
        prepare(args.check)
    cases=archive()
    if args.recovery:
        output(ROOT/"recovery.csv",row_recovery.recovery("row-fence","row-fence-pack",cases,PAIRS),args.check)
    print("validated",len(cases),"bounded-difference cases")
