"""Change preparation only. The C63 fixtures and reader budgets are frozen."""
from armprobe.report import require
from row_compact import read
import row_mend_arm as mend
import row_peel_arm as peel

ROOT = mend.ROOT.parent/"panel32"
NAMES = tuple("direct-or-csr fast4 rot8 peel16 mend panel folded prefix packed copypacked small word4 word8 word-rot".split())


def manifest(args):
    cases = read(mend.ROOT/"cases.csv")
    work = {(x["case"],x["method"]):x for x in read(mend.ROOT/"arm/work.csv")}
    plans = read(mend.ROOT/"plans.csv")
    require(len(cases)==len(plans)==23 and len(work)==5*len(cases),"parent")
    jobs = {}
    frozen = []
    for case,plan in zip(cases,plans,strict=True):
        m = int(case["m"])
        name = case["case"]
        require(plan["case"]==name,"case order")
        if args.smoke and m!=mend.LENGTHS[0]:
            continue
        if not args.offline:
            if args.saved:
                data = (mend.FIXTURES/(name+".pmm1")).read_bytes()
                words = mend.grid.sf.raw_words(case,data)
            else:
                axes = [mend.make_axis(s,case["shape"]) for s in range(2)]
                rec,words = mend.fixture(name,m,case["shape"],axes)
                require({k:str(v) for k,v in rec.items()}==case,"fixture drift")
            require(len(words)==m,"row count")
        costs = {}
        for method in NAMES[3:11]:
            source = work[name,"peel16" if method in ("peel16","small") else "mend"]
            costs[method] = {k:int(v) if k not in ("case","method") else v for k,v in source.items()}
            costs[method]["method"] = method
        # Match the accelerated 8-to-1 input conversion on both direct
        # LUT widths and the signed-address rotation comparator.
        for method in NAMES[11:]:
            width = 4 if method=="word4" else 8
            groups = 128//width
            slots = groups*(1<<width)
            costs[method] = dict(case=name,method=method,groups=groups,keys=slots,words=slots,
                                 pitch=1<<width,left_B=16*m,work_B=8*slots,
                                 work_read_B=8*(slots+groups*(m-1)),work_write_B=8*slots)
        jobs[name] = None,case,costs
        frozen.append(plan)
    return jobs,frozen


def main(args):
    jobs,plans = manifest(args)
    peel.run(ROOT,"panel32",NAMES,jobs,plans,args)
    if not args.plan and not args.smoke:
        rows = {(r["case"],r["method"]): r for r in read(ROOT/"arm/counts.csv") if r["phase"]=="full"}
        pairs = [("fast4","word4"),("rot8","word-rot"),*(("mend",n) for n in NAMES[5:10])]
        for name in jobs:
            for left,right in pairs:
                for field in ("insns","loads","stores","left_B","work_B","work_read_B","work_write_B"):
                    require(rows[name,left][field]==rows[name,right][field],
                            f"reader changed {name} {left} {right} {field}")


if __name__=="__main__":
    main(peel.options(__doc__,"panel32",NAMES))
