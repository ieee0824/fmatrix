"""Separate instruction counts from storage and one-time preparation in the guest."""
from argparse import ArgumentParser
from statistics import median

from armprobe.report import require
from row_compact import read
from row_order import output
from row_translate import archive, NAMES, CONTROLS
from row_translate_arm import RUN, ROOT


def summarize():
    ref=archive()
    raw=read(ROOT/"counts.csv")
    by={(r["case"],r["phase"],r["method"]):r for r in raw}
    require(len(by)==len(raw)==2*len(RUN)*len(NAMES),"missing or extra ARM record")

    def val(name,label,col="insns",phase="full"):
        return int(by[name,phase,label][col])

    def storage(n,a):
        return val(n,a,"left_B")+val(n,a,"work_B")

    for a in NAMES[len(CONTROLS):]:
        for group in ("all","public","designed","synthetic","colex"):
            keys=[n for n in RUN if group=="all" or ref[n]["suite"]==group]
            times,areas,breakeven=[],[],[]
            for n in keys:
                count=val(n,a)
                setup=val(n,a,phase="setup")
                best=min(val(n,b) for b in CONTROLS)
                times.append(best/count)
                areas.append(min(storage(n,b) for b in CONTROLS)/storage(n,a))
                if count<best:
                    hits=[(setup-val(n,b,phase="setup"))//(val(n,b)-count)+1 for b in CONTROLS]
                    r=max(1,*hits)
                    require(all(setup+r*count < val(n,b,phase="setup")+r*val(n,b) for b in CONTROLS),"wrong point")
                    require(r==1 or any(setup+(r-1)*count >= val(n,b,phase="setup")+(r-1)*val(n,b) for b in CONTROLS),
                            "nonminimal point")
                    breakeven.append(r)

            def ratio(b):
                return f"{median(val(n,b)/val(n,a) for n in keys):.6f}"

            yield dict(method=a,group=group,cases=len(keys),dense_ops_ratio=ratio("dense"),
                       direct_ops_ratio=ratio("direct-or-csr"),single_ops_ratio=ratio("delta"),
                       best_ops_ratio=f"{median(times):.6f}",fewest_insns=sum(x>1 for x in times),
                       smallest=sum(x>1 for x in areas),
                       both=sum(x>1 and y>1 for x,y in zip(times,areas,strict=True)),
                       setup_allocated_B=median(val(n,a,"allocated_B","setup") for n in keys),
                       prep_ops_ratio=f"{median(val(n,'pair','insns','setup')/val(n,a,'insns','setup') for n in keys):.6f}",
                       first_when_winning=median(breakeven) if breakeven else "")


if __name__=="__main__":
    ap=ArgumentParser(description=__doc__)
    ap.add_argument("--check",action="store_true")
    output(ROOT/"summary.csv",summarize(),ap.parse_args().check)
