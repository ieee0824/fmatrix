"""Compare byte-window contraction and emission from representative rows."""
from armprobe.report import require
from row_compact import read
from row_match import FIXTURES
import row_peel_arm as peel
import row_jump_arm as jump

ROOT = peel.ROOT.parent/"shorten"
NAMES = tuple("direct-or-csr fast4 rot8 peel16 small word4 word8 word-rot batched flat stream prefix16 plain codes track copytrack".split())
SMOKE = jump.SMOKE
band = jump.band


def main(args):
    jobs,plans = {},[]
    old = {(r["case"],r["method"]):r for r in read(ROOT/"plans.csv")} if args.offline or args.saved else {}
    refs = {(r["case"],r["method"]):r for r in read(peel.ROOT/"plans.csv")}
    for name,(_,r,work),parent in jump.jobs_for(args):
        words = None
        if not args.saved and not args.offline:
            words = peel.sf.raw_words(r,(FIXTURES/(name+".pmm1")).read_bytes())
        prefix,short = peel.prepare(r,"prefix16",words,old)
        if (name,"prefix16") in refs:
            ref = refs[name,"prefix16"]
            require(all(str(v)==ref[k] for k,v in prefix.items()),"prefix comparison")
        tasks = {m:work[m] for m in NAMES[3:9]}
        for m in NAMES[9:]:
            tasks[m] = dict(short if m in NAMES[11:] else work["batched"],method=m)
        jobs[name] = None,r,tasks
        plans.extend((parent,prefix))
        print(name,"verified",flush=True)
    require(len(jobs)==(len(SMOKE) if args.smoke else 66),"source roster")
    peel.run(ROOT,"shorten",NAMES,jobs,plans,args)
    if args.smoke or args.plan:
        return
    rows = {(r["case"],r["method"]):r for r in read(ROOT/"arm/counts.csv") if r["phase"]=="full"}
    for name in jobs:
        controls = [("flat","batched"),("stream","batched"),("word4","fast4"),("word-rot","rot8")]
        for a,b in controls+[(m,"plain") for m in NAMES[13:]]:
            for key in ("insns","loads","stores","left_B","work_B","work_read_B","work_write_B"):
                require(rows[name,a][key]==rows[name,b][key],f"changed reader {name} {a} {b} {key}")
        for key in ("left_B","work_B","work_read_B","work_write_B"):
            require(rows[name,"prefix16"][key]==rows[name,"track"][key],"prefix layout")


if __name__=="__main__":
    main(peel.options(__doc__,"shorten",NAMES))
