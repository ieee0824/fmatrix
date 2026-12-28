"""Check local, one-move and single-pass repairs against shortest signed prefix paths."""
from collections import Counter

from armprobe.report import require
from row_compact import read
from row_order import output
from row_states_arm import measure
from row_peel_arm import options
from row_paths_arm import contents
import row_overlap_arm as prior

ROOT = prior.ROOT.parent/"shifts"
NAMES = ("dense","index","signed","aligned","tuned","book","stagger","single","batch","local","cached","bypass","path")
ODD = 0xaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa


def describe(r):
    single = batch = native = negative = total = 0
    for x in contents(r)[0]:
        d = x^(x>>1)
        s = ((d+(d & ~(d<<1) & ~ODD))^ODD) & d
        e = d & ~(s | (s>>1))
        f,n = (s|e).bit_count(),((s|e)&~x).bit_count()
        total += f
        negative += n
        h,t = f%4,n%4
        if t<=h:
            continue
        native += 1
        options = (s|(e<<1)) & ((s|e)>>1)
        down = options & (x^s)
        up = options ^ down
        for v in (up,down):
            require(not v&((v<<1)|(v<<2)),"overlapping changes")
        single += bool((t-h==1 and down) or (4-t==1 and up))
        batch += down.bit_count()>=t-h or up.bit_count()>=4-t
    require((total,negative,native)==tuple(int(r[k])for k in ("signed","negative","dp")),"prior terms")
    require(0<=single<=batch<=int(r["better"]),"partial repair")
    return dict(r,single=single,batch=batch)


def jobs_for(smoke=False,offline=False,saved=False):
    old = read(prior.ROOT/"cases.csv")
    require(Counter(r["band"] for r in old)==prior.turns.BANDS,"bands")
    if smoke:
        old = [r for r in old if r["case"] in prior.SMOKE]
        require(len(old)==len(prior.SMOKE),"smoke cases")
    if offline or saved:
        rows = read(ROOT/"cases.csv")
        for a,b in zip(old,rows,strict=True):
            require(all(b[k]==v for k,v in a.items()),"operand drift")
            if saved:
                contents(b)
    else:
        rows = [describe(r) for r in old]
    jobs = {r["case"]:(None,r,{}) for r in rows}
    require(len(jobs)==len(rows),"duplicate case")
    return jobs


def shape(name,items):
    as_prior = {"single":"aligned","batch":"aligned","local":"tuned","cached":"book","bypass":"aligned","path":"tuned"}
    return prior.shape(as_prior.get(name,name),items)


def verify(jobs,counts):
    require(len(counts)==len(jobs)*len(NAMES)*2,"trace inventory")
    for c,items in jobs.items():
        row = items[1]
        m,terms,single,batch,best = (int(row[k])for k in ("m","signed","single","batch","better"))
        require(0<=single<=batch<=best<=m,"repairs")
        for name in NAMES:
            left,work = shape(name,items)[:2]
            for phase in ("setup","full"):
                t = counts[c,phase,name]
                expect = dict(m=m,k=128,left_B=left,work_B=work,dst_read_B=0,dst_write_B=0)
                if phase=="full":
                    expect.update(allocated_B=0,dst_write_B=16*m)
                    if name!="dense":
                        expect.update(work_write_B=work,work_read_B=0 if name=="index" else 8*terms)
                else:
                    require(int(t["allocated_B"])>=left,"missing plan")
                require(int(t["insns"])>0,"empty trace")
                for k,v in expect.items():
                    require(int(t[k])==v,f"{c} {name} {phase} {k} got {t[k]}, expected {v}")
        def cost(name):
            return int(counts[c,"full",name]["insns"])
        for name,saved in (("single",single),("batch",batch),("tuned",best),("local",best),("bypass",0),("path",best)):
            require(cost("aligned")-cost(name)==9*saved,f"{c} {name} tail savings")
        require(cost("cached")==cost("book"),"header cost")
    if len(jobs)==45:
        totals = [sum(int(r[k])for _,r,_ in jobs.values()) for k in ("m","single","batch","better")]
        require(totals==[306815,26853,34325,35054],"repair inventory")


def main(args):
    jobs = jobs_for(args.smoke,args.offline,args.saved)
    if not args.smoke:
        output(ROOT/"cases.csv",[r for _,r,_ in jobs.values()],args.check)
    if args.plan:
        return
    dest = ROOT/"arm/counts.csv"
    if args.offline:
        table = read(dest)
        counts = {(r["case"],r["phase"],r["method"]):r for r in table}
        require(len(counts)==len(table),"duplicate trace")
    else:
        counts,_,_ = measure(jobs,methods=NAMES,replay=False,experiment="shifts",roster=NAMES,layout=shape)
    verify(jobs,counts)
    if not args.smoke:
        output(dest,counts.values(),args.check)
    print("verified",len(counts)//2,"products per direction and nine instructions per repair")


if __name__=="__main__":
    main(options(__doc__,"shifts",NAMES))
