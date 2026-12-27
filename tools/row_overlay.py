"""Measure overlapping adjacent weight layers using one linear low table."""
from argparse import ArgumentParser
from math import comb

from armprobe.report import require
import row_colex
import row_shelf
from row_order import output
import row_recovery

ROOT = row_colex.ROOT/"overlay"
CONTROLS = row_colex.CONTROLS+("half","long","near-table","mirror-table","fold11","fold12","fold13")
RUNS = tuple("over"+str(w) for w in range(8,15))
NAMES = CONTROLS+RUNS+("over13-go",)
PAIRS = [(x,y) if not x.endswith("-go") else (y,x) for i,x in enumerate(NAMES) for y in NAMES[:i]]
PRIMARY = " ".join(a+"/"+b for a,b in PAIRS)


def archive(write=False):
    return row_colex.archive(write)


def stats(item):
    n,a,m=map(int,(item["k"],item["degree"],item["m"]))
    for width in range(8,15):
        p=min(n-1,width)
        top=min(a,n-p)
        masks=sum(comb(n-p,j) for j in range(top+1))
        valid=[a-j for j in range(top+1) if 0<=a-j<=p]
        levels=sorted({min(k,p-k) for k in valid if 0<k<p})
        s,t=min(levels),max(levels)
        require(levels==list(range(s,t+1)), "contiguous weight range")
        # Add layer cardinalities and remove the adjacent overlap.
        slots=sum(comb(p,i) for i in levels)-sum(comb(p-1,i) for i in levels[:-1])
        require(slots==sum(comb(p-1,j) for j in range(s-1,t+1)), "storage identity")
        layers=sum(comb(p-1,i) for i in range(t+1))
        chunks=sum(p-i for i in range(1,t+1))
        active=sum(comb(n-p,a-k) for k in valid)
        rev=sum(comb(n-p,a-k) for k in valid if 2*k>p)
        rows=sum(comb(n-p,a-k)*comb(p,k) for k in valid)
        require(rows==m and 0<active<=masks, "row count")
        # Operations on a four-lane vector, counting the seed multiply
        # separately and one addition per row even for a zero operand.
        adds=layers-1+chunks+2*(masks-1)+m+rev+(2*(p-1) if rev else 0)
        yield dict(case=item["case"],method="over"+str(width),p=p,first=s,last=t,
                   low_runs=chunks,high_masks=masks,active=active,back=rev,slots=slots,
                   built=layers,stack=top+1,adds=adds,multiplies=1,
                   left_B=3+2*(t+1+chunks)+4*(top+1),work_B=8*(slots+top+1),
                   work_write_B=8*(layers+masks))


def costs(r):
    prev=row_shelf.costs(r)
    out={k:prev[k] for k in CONTROLS}
    for row in stats(r):
        out[row["method"]]=row["left_B"],row["work_B"]
    out["over13-go"]=out["over13"]
    return out


def cap(label,r):
    name=label.removeprefix("setup-")
    if name in row_colex.CONTROLS:
        return row_colex.cap(label,r)
    return max(1,min(2048,(24<<20)//(4*costs(r)[name][0]+(16<<10))))


def check_plans(refs,plans,setup=False):
    require(refs.keys()==plans.keys(),"overlay roster")
    for name,r in refs.items():
        expected={("setup-" if setup else "")+x:v for x,v in costs(r).items()}
        require(expected==plans[name],f"{name}: {plans[name]} != {expected}")


class Pack:
    NAMES=tuple("setup-"+v for v in NAMES)
    PAIRS=[("setup-"+x,"setup-"+y) for x,y in PAIRS]

    @staticmethod
    def check_plans(refs,plans):
        check_plans(refs,plans,True)


if __name__=="__main__":
    ap=ArgumentParser(description=__doc__)
    ap.add_argument("--check",action="store_true")
    ap.add_argument("--recovery",action="store_true")
    args=ap.parse_args()
    cases=archive()
    output(ROOT/"runs.csv",(z for r in cases.values() for z in stats(r)),args.check)
    if args.recovery:
        output(ROOT/"recovery.csv",row_recovery.recovery("row-overlay","row-overlay-pack",cases,PAIRS),args.check)
    print("validated",len(cases),"overlay shapes")
