"""Use a folded low table and a bounded bit counter to stream fixed-weight rows."""
from argparse import ArgumentParser
from math import comb

from armprobe.report import require
import row_colex
import row_mirror
from row_order import output
import row_recovery

ROOT = row_colex.ROOT/"shelf"
CONTROLS = row_colex.CONTROLS+("short","half","long","near-table","mirror-table")
RUNS = ("full","tape","fold11","fold12","fold13")
NAMES = CONTROLS+RUNS+("fold13-go",)
PAIRS = [(x,y) if not x.endswith("-go") else (y,x) for i,x in enumerate(NAMES) for y in NAMES[:i]]
PRIMARY = " ".join(a+"/"+b for a,b in PAIRS)


def archive(write=False):
    return row_colex.archive(write)


def stats(item):
    n,a,m=map(int,(item["k"],item["degree"],item["m"]))
    for width,name in zip((13,13,11,12,13),RUNS,strict=True):
        p=min(width,n-1)
        r=a if name=="full" else min(p//2,a)
        top=min(a,n-p)
        slots=sum(comb(p,i) for i in range(r+1))
        low=sum(p-k+1 for k in range(1,r+1))
        blocks=sum(comb(n-p,j) for j in range(top+1))
        left=3+4*(low+top+1)+(blocks if name=="tape" else 0)
        back=back_rows=rows=single=0
        for j in range(top+1):
            k=a-j
            copies=comb(n-p,j)
            count=copies*comb(p,k)
            rows+=count
            if k>r:
                k=p-k
                back_rows+=count
                back+=copies
            if k==1:
                single+=count
        require(m==rows and top<=p and slots<8192 and (slots<=4096 or name=="full"),"low table")
        # The loop starts from zero even for the total of low columns,
        # the first entries of each table and the empty high mask.
        adds=slots-1+blocks-1+m+back+(p if back else 0)
        yield dict(case=item["case"],method=name,p=p,levels=r,low_runs=low,high_runs=blocks,
                   slots=slots,rows=m,back_runs=back,back_rows=back_rows,singles=single,
                   adds=adds,left_B=left,work_B=8*slots,work_write_B=8*(slots+blocks-1))


def costs(r):
    prev=row_colex.costs(r)
    prev.update(row_mirror.costs(r))
    out={k:prev[k] for k in CONTROLS}
    for row in stats(r):
        out[row["method"]]=row["left_B"],row["work_B"]
    out["fold13-go"]=out["fold13"]
    return out


def cap(label,r):
    name=label.removeprefix("setup-")
    if name in row_colex.CONTROLS:
        return row_colex.cap(label,r)
    return max(1,min(2048,(24<<20)//(4*costs(r)[name][0]+(16<<10))))


def check_plans(refs,plans,setup=False):
    require(refs.keys()==plans.keys(),"shelf roster")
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
        output(ROOT/"recovery.csv",row_recovery.recovery("row-shelf","row-shelf-pack",cases,PAIRS),args.check)
    print("validated",len(cases),"shelf shapes")
