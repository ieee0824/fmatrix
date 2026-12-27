"""All translation parents, two bounded scans and a byte certificate for every case."""
import csv
import io
import subprocess
from argparse import ArgumentParser

from armprobe.report import require
import factor_inputs
from row_compact import read
from row_order import output
import row_recovery
import row_translate as raw

ROOT = raw.ROOT/"priced"
CONTROLS = raw.CONTROLS+("delta","window","pair","blend","prefix")
MODES = ("probe8","probe64","price1","price2")
NAMES = CONTROLS+MODES
PAIRS = [(a,b) for j,a in enumerate(NAMES) for b in NAMES[:j]]
PRIMARY = " ".join(a+"/"+b for a,b in PAIRS if a in MODES)


def extra():
    yield "tie","9",9,[0,1,510,511,510,511]
    yield "priced","mixed",8,[62,255,62,63,0,63]
    for r in (0,1,2):
        full = (1<<126)-2
        before = full & ~((1<<(1+r))-1)
        yield "distant",str(r),128,[0,1,before,before+1]+64*[0]+[1<<126,1<<127,full,full+1]
    for n in (257,4095,32767):
        values=[(0xffff0000 | (j//2 if j%2==0 else 65535-j//2)) for j in range(n)]
        yield "nearest",str(n),32,[v for v in values for _ in range(2)]


def generate():
    for v in extra():
        row=raw.build(*v)
        row["suite"]="challenge"
        yield row


def scan(items,priced):
    args=["go","run","./tools/translatecheck"]
    if priced:
        args.append("--prices")
    args.extend(str(raw.FIXTURES/(r["case"]+".pmm1")) for r in items)
    p=subprocess.run(args,cwd=raw.REPO,text=True,stdout=subprocess.PIPE,check=True)
    return csv.DictReader(io.StringIO(p.stdout))


def prepare(check):
    raw.FIXTURES.mkdir(parents=True,exist_ok=True)
    base=raw.archive(True)
    new=list(generate())
    output(ROOT/"extra.csv",new,check)
    output(ROOT/"extra-plans.csv",scan(new,False),check)
    output(ROOT/"profiles.csv",scan([*base.values(),*new],True),check)


def archive(write=False):
    refs=raw.archive(write)
    new=read(ROOT/"extra.csv")
    previous=read(ROOT/"extra-plans.csv")
    require(len(new)==8 and len(previous)==8*(2+len(raw.MODES)),"priced challenges")
    if write and any(not (raw.FIXTURES/(v["case"]+".pmm1")).is_file() for v in new):
        output(ROOT/"extra.csv",generate(),True)
    for r in new:
        case=r["case"]
        if write:
            factor_inputs.check((raw.FIXTURES/(case+".pmm1")).read_bytes(),r)
        r.update({p["method"]:p for p in previous if p["case"]==case})
        refs[case]=r
    require(len(refs)==len({r["inputs"] for r in refs.values()})==92,"priced manifest")
    rows=read(ROOT/"profiles.csv")
    profiles={(p["case"],p["method"]):p for p in rows}
    require(len(rows)==len(profiles)==92*5,"priced profile count")
    for name,r in refs.items():
        m=int(r["m"])
        for method in ("probe0",)+MODES:
            p=profiles[name,method]
            r[method]=p
            rec,lit,alt,adds,nread,sz=map(int,(p["records"],p["literals"],p["alternating"],p["adds"],
                                             p["reads"],p["left_B"]))
            require(0<=alt<=rec-lit and 0<=lit<=rec<=m and nread+lit==m and adds>=nread
                    and sz==rec+5*(rec-lit)+alt+adds-nread and int(p["work_B"])==0,"price stream")
            if method.startswith("probe"):
                require(int(p["inspected"])<=4*m*int(method[5:]),"probe limit")
        def cost(method,lower=False):
            p=r[method]
            return int(p["lower_B" if lower else "left_B"]),int(p["lower_adds" if lower else "adds"])
        require(cost("probe0")==cost("pair"),"longest parent reference")
        require(cost("price1")==cost("price1",True)<=min(cost("delta"),cost("window")),"period one")
        require(cost("price2")==cost("price2",True)<=min(cost("price1"),cost("blend"),cost("pair")),"period two")
        require(cost("price2")<=cost("probe64")<=cost("probe8")<=cost("probe0"),"monotone upper")
        for p in ("probe0","probe8","probe64"):
            require(cost(p,True)<=cost("price2") and (int(r[p]["capped"])>0 or
                    cost(p,True)==cost("price2")==cost(p)),"uncertified price")
        if r["source"]=="nearest":
            j=int(r["layout"])
            require(cost("price2")== (56+7*(j-2),50+3*(j-2)),"nearest example")
        elif r["source"]=="distant":
            diff=125-int(r["layout"])
            require(all(v-u>=diff for u,v in zip(cost("price2"),cost("blend"),strict=True)),"distant example")
        elif name=="tr-priced-mixed":
            require(cost("price2")== (29,22),"alternating anchor")
        elif name=="tr-tie-9":
            require(cost("price2")== (23,13),"short tie")
    return refs


def costs(r):
    bank=raw.costs(r)
    d={x:bank[x] for x in CONTROLS}
    d.update({x:(int(r[x]["left_B"]),0) for x in MODES})
    return d


def cap(label,r):
    if label.removeprefix("setup-") not in MODES:
        return raw.cap(label,r)
    return max(1,min(2048,(24<<20)//(1536*int(r["m"])+(128<<10))))


def check_plans(refs,plans,setup=False):
    require(refs.keys()==plans.keys(),"priced roster")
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
        output(ROOT/"recovery.csv",row_recovery.recovery("row-priced","row-priced-pack",cases,PAIRS),args.check)
    print("validated",len(cases),"translation price cases")
