"""Nearest-parent runs, reverse tails and constrained depth in increasing mask order."""
from argparse import ArgumentParser
from math import comb

from armprobe.report import require
import row_colex
from row_order import output
import row_recovery

ROOT = row_colex.ROOT/"mirror"
CONTROLS = row_colex.CONTROLS+("path","path-table","jump-table","half")
RUNS = ("near","last","mirror")
LEVELS = ("level1","level2","level3")
NAMES = CONTROLS+RUNS+tuple(v+"-table" for v in RUNS)+LEVELS+("mirror-go","level3-go")
PAIRS = [(x,y) if not x.endswith("-go") else (y,x) for i,x in enumerate(NAMES) for y in NAMES[:i]]
PRIMARY = " ".join(a+"/"+b for a,b in PAIRS)


def archive(write=False):
    return row_colex.archive(write)


def stats(r):
    n,a,m=map(int,(r["k"],r["degree"],r["m"]))
    q=n-a
    # Evaluate the extremum directly, independent of the integer
    # divisions that select the jump in Go.
    short=min(max(sum(min(j,a) for j in range(1,k+1))-(k-t)*(t-1)+(q-k)*(k-1)
                  for k in range(t,min(q,a+1)+1)) for t in range(2,min(q,a+1)))
    base=sum(min(j,a) for j in range(1,q+1))
    for h,name in enumerate(LEVELS,1):
        save=max(min(sum(max(0,i+1-j) for j in range(h))-1,q-max(i,a-1)) for i in range(1,q))
        width=h if base-save<short else 0
        yield dict(case=r["case"],method=name,intervals=a*q,words=2*a*q,types=n,back=0,
                   rows=m,shortcut=width,depth=min(short,base-save),adds=m+n+a-3+max(1,width),
                   left_B=3+8*a*q+2*n,work_B=16*n,parents=m-1)
    for label,j in zip(RUNS,(0,1,a-1),strict=True):
        tails=range(a-j,a)
        back=sum(comb(2*i+1,i) for i in tails)
        intervals=sum(a-i if i in tails else a for i in range(q))
        special=int(n==2*a and j>0)
        words=intervals+j-special
        constants=n-1+j-special
        # A regular tail uses a separate positive parent to make its
        # first child, then reads every reversed parent. The central
        # exception makes that child from the partial seed instead.
        for table in (False,True):
            work=16*(n-1-special) if table else 0
            diffs=n-1-special if table else intervals-special
            yield dict(case=r["case"],method=label+("-table" if table else ""),intervals=intervals,
                       words=words,types=constants,back=back,rows=m,shortcut=0,depth="",
                       adds=m+a-2+diffs+j,left_B=3+4*words,work_B=work,parents=m-1+j-special)


def costs(r):
    prev=row_colex.costs(r)
    out={k:prev[k] for k in CONTROLS}
    for row in stats(r):
        out[row["method"]]=row["left_B"],row["work_B"]
    out["mirror-go"]=out["mirror"]
    out["level3-go"]=out["level3"]
    return out


def cap(label,r):
    name=label.removeprefix("setup-")
    if name in CONTROLS:
        return row_colex.cap(label,r)
    return max(1,min(2048,(24<<20)//(4*costs(r)[name][0]+(16<<10))))


def check_plans(refs,plans,setup=False):
    require(refs.keys()==plans.keys(),"mirror roster")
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
        output(ROOT/"recovery.csv",row_recovery.recovery("row-mirror","row-mirror-pack",cases,PAIRS),args.check)
    print("validated",len(cases),"mirror shapes")
