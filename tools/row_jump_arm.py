"""Match all byte refinements and compiled writers to the scalar classifier."""
from armprobe.report import require
from row_compact import read
from row_match import FIXTURES
import row_peel_arm as peel
import row_splitvote_arm as split

ROOT = peel.ROOT.parent/"jump"
NAMES = tuple("direct-or-csr fast4 rot8 peel16 small word4 word8 word-rot meet blocks gaps jump writer batched fused copyfused".split())
KEYS = ("case","m","k","degree","nnz","minimum","maximum","inputs","answer")
SMOKE = (*peel.SMOKE,"splitvote-clean-1021","splitvote-missing-1021")


def band(c):
    if c.startswith("corpus-"):
        return "public"
    if c.startswith("trap-"):
        return "trap"
    if c.startswith("suffixes-"):
        return "suffix"
    require(c.startswith("splitvote-"),"unexpected source")
    return "dependent" if c.split("-")[1] in ("repeat","scramble","missing","plus","minus","mixed","uneven") else "independent"


def jobs_for(args):
    for root in (peel.ROOT,split.ROOT):
        old = {(p["case"],p["method"]):p for p in read(root/"plans.csv")}
        for row in read(root/"cases.csv"):
            name = row["case"]
            if args.smoke and name not in SMOKE:
                continue
            r = dict({k:row[k] for k in KEYS},band=band(name))
            words = None
            if not args.offline:
                words = peel.sf.raw_words(r,(FIXTURES/(name+".pmm1")).read_bytes())
            plan,ordinary = peel.prepare(r,"peel16",None if args.saved else words,old)
            ref = old[name,"peel16"]
            require(all(str(v)==ref[k] for k,v in plan.items()),"scalar partition drift")
            work = {"peel16":ordinary}
            for method in NAMES[4:]:
                if method.startswith("word"):
                    width = 4 if method=="word4" else 8
                    groups = 128//width
                    slots = groups*(1<<width)
                    m = int(r["m"])
                    work[method] = dict(case=name,method=method,groups=groups,keys=slots,words=slots,
                                        pitch=1<<width,left_B=16*m,work_B=8*slots,
                                        work_read_B=8*(slots+groups*(m-1)),work_write_B=8*slots)
                else:
                    work[method] = dict(ordinary,method=method)
            yield name,(None,r,work),plan


def main(args):
    jobs,plans = {},[]
    for name,job,plan in jobs_for(args):
        jobs[name] = job
        plans.append(plan)
        print(name,"verified",flush=True)
    require(len(jobs)==len(plans)==(len(SMOKE) if args.smoke else 66),"source roster")
    peel.run(ROOT,"jump",NAMES,jobs,plans,args)
    if args.smoke or args.plan:
        return
    rows = {(r["case"],r["method"]):r for r in read(ROOT/"arm/counts.csv") if r["phase"]=="full"}
    for name in jobs:
        for a,b in [(m,"small") for m in NAMES[8:]]+[("word4","fast4"),("word-rot","rot8")]:
            for key in ("insns","loads","stores","left_B","work_B","work_read_B","work_write_B"):
                require(rows[name,a][key]==rows[name,b][key],f"changed reader {name} {key}")


if __name__=="__main__":
    main(peel.options(__doc__,"jump",NAMES))
