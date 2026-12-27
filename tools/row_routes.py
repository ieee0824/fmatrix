"""Prefix, suffix and sequential exact DP shortcuts, with identical byte accounting."""
import csv
import io
from itertools import combinations, islice
from random import Random
import subprocess
from argparse import ArgumentParser

from armprobe.report import require
import factor_inputs
from row_compact import read
from row_order import output
import row_fence as base
import row_priced
import row_recovery
import row_translate as raw

ROOT = base.ROOT/"routes"
CONTROLS = ("dense","direct-or-csr","lut4","lut8","work","pair","probe8","price2","fence")
MODES = ("octets","front4","carry","both","both8")
NAMES = CONTROLS+MODES
PAIRS = [(a,b) for j,a in enumerate(NAMES) for b in NAMES[:j]]
PRIMARY = " ".join(a+"/"+b for a,b in PAIRS if a in MODES)


def extra():
    # Block layouts from the two proofs in table/ROUND2.
    for n in (99,1365):
        bits = [sum(1<<((i%3)*26+2*j+((i//3)>>j&1)) for j in range(13)) for i in range(n)]
        last = [v+(1<<79) for v in bits]
        yield "extend",str(n),80,[last[(4*i)%n] for i in range(n)]+[v+(1<<78) for v in bits]+last
    for n in (48,585):
        first, last = [], []
        triples = ((t,j) for t in combinations(range(32),3) for j in range(2))
        for i,(t,j) in enumerate(islice(triples,n)):
            v = sum(1<<(5+32*j+z) for z in t)
            tag = 2*i+(1-i.bit_count()%2)
            first.extend((v+30,31,tag<<69,tag<<84))
            last.extend((v,v,1))
        yield "rare",str(n),99,first+[1]+last
    for k in (8,16,80,128):
        for m in (127,4093):
            rand=Random(2026122799+13*m+61*k)
            yield "front",f"{m}x{k}",k,[rand.getrandbits(k) for _ in range(m)]


def generate():
    for v in extra():
        row=raw.build(*v)
        row["suite"]="route"
        yield row


def scan(items,flag):
    args=["go","run","./tools/translatecheck",flag]
    args.extend(str(raw.FIXTURES/(r["case"]+".pmm1")) for r in items)
    p=subprocess.run(args,cwd=raw.REPO,text=True,stdout=subprocess.PIPE,check=True)
    return csv.DictReader(io.StringIO(p.stdout))


def prepare(check):
    refs=base.archive(True)
    new=list(generate())
    output(ROOT/"extra.csv",new,check)
    output(ROOT/"extra-plans.csv",row_priced.scan(new,False),check)
    output(ROOT/"extra-prices.csv",row_priced.scan(new,True),check)
    output(ROOT/"extra-fence.csv",scan(new,"--fence"),check)
    output(ROOT/"profiles.csv",scan([*refs.values(),*new],"--routes"),check)


def fields(p,*names):
    return tuple(int(p[v]) for v in names)


def archive(write=False):
    refs=base.archive(write)
    new=read(ROOT/"extra.csv")
    require(len(new)==12,"extra route cases")
    if write and any(not (raw.FIXTURES/(v["case"]+".pmm1")).is_file() for v in new):
        output(ROOT/"extra.csv",generate(),True)
    for r in new:
        case=r["case"]
        if write:
            factor_inputs.check((raw.FIXTURES/(case+".pmm1")).read_bytes(),r)
        refs[case]=r
    require(len(refs)==len({r["inputs"] for r in refs.values()})==104,"route manifest")
    for label,n in (("plans",2+len(raw.MODES)),("prices",5),("fence",3)):
        previous=read(ROOT/("extra-"+label+".csv"))
        require(len(previous)==12*n,"route "+label)
        for r in new:
            old={p["method"]:p for p in previous if p["case"]==r["case"]}
            require(len(old)==n,"duplicate "+label)
            r.update(old)
    rows=read(ROOT/"profiles.csv")
    profiles={(p["case"],p["method"]):p for p in rows}
    require(len(rows)==len(profiles)==104*len(MODES),"route profiles")
    for name,r in refs.items():
        m,k=fields(r,"m","k")
        price=fields(r["price2"],"left_B","adds")
        if r["source"]=="extend":
            n=int(r["layout"])
            require(price==(30*n+8,29*n+2),"left extension cost")
        for method in MODES:
            p=profiles[name,method]
            r[method]=p
            path=p["path"]
            expected={"octets":("links",),"front4":("forward",),"carry":("carry",),
                      "both":("forward","carry"),"both8":("forward","carry")}
            require(path in ("steps","suffix")+expected[method],"route type")
            cost=fields(p,"left_B","adds")
            lower=fields(p,"lower_B","lower_adds")
            ref=r["probe8" if method=="both8" and path=="suffix" else "price2"]
            require(cost==fields(ref,"left_B","adds") and lower==fields(ref,"lower_B","lower_adds")
                    and lower<=price<=cost,name+" "+method+" cost")
            rec,lit,alt,adds,nread,sz=fields(p,"records","literals","alternating","adds","reads","left_B")
            require(0<=alt<=rec-lit and 0<=lit<=rec<=m and nread+lit==m and adds>=nread
                    and sz==rec+5*(rec-lit)+alt+adds-nread and int(p["work_B"])==0,"price stream")
            digits,blocks,tests,parents,extensions,hits=fields(p,"digits","blocks","tests","parents","extensions","hits")
            bound={"octets":24*m+1,"front4":21*m+1,"carry":24*m+1,"both":45*m+2,"both8":45*m+2}
            require(0<=parents+extensions<=tests<=bound[method] and 0<=hits<=tests,"search limit")
            require((path=="steps")== (r["fence"]["path"]=="steps"),"step recognition")
            if path=="steps":
                require(0<=digits<blocks<=k+1 and blocks<=rec<=4*blocks and tests==0,"digit chain")
            else:
                require(digits==blocks==0,"failed recognition")
            if path=="suffix":
                require(all(p[v]==ref[v] for v in ref if v!="method"),"different fallback")
            else:
                require(fields(p,"inspected","capped")== (0,0) and lower==cost,"unexpected fallback")
        require(all(v==r["fence"][key] for key,v in r["octets"].items() if key!="method"),"octet control")
        require(all(r["both"][v]==r["both8"][v] for v in
                    ("path","tests","parents","extensions","hits")),"unequal budgets")
        passed=r["front4"]["path"]!="suffix"
        expected=r["front4"] if passed else r["carry"]
        require(r["both"]["path"]==expected["path"],"route order")
        for key in ("tests","parents","extensions","hits"):
            require(int(r["both"][key])==int(r["front4"][key])+(0 if passed else int(r["carry"][key])),
                    "sequential accounting")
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
    require(refs.keys()==plans.keys(),"route roster")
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
        output(ROOT/"recovery.csv",row_recovery.recovery("row-routes","row-routes-pack",cases,PAIRS),args.check)
    print("validated",len(cases),"routed search cases")
