"""Test matched instruction-order variants over three to ten lookup tables."""
from array import array
from random import Random

from armprobe.report import require
from row_compact import read
from row_match import FIXTURES
import row_jump_arm as jump
import row_peel_arm as peel
import row_regscan_arm as ref

ROOT = ref.ROOT.parent/"slots"
NAMES = tuple("direct-or-csr word-rot track word turn wide word-src word-sum word-dag turn-src turn-sum turn-dag wide-src wide-sum wide-dag copydag".split())
GROUPS = (3,5,6,7,8,9,10)
EXTRA = {f"slots-{g:02}-{m}":(g,m) for m in (257,4096) for g in GROUPS}
SMOKE = {f"regscan-{g:02}" for g in GROUPS}|{"corpus-mnist-2","slots-10-257"}


def band(c):
    if c in EXTRA:
        return "short" if EXTRA[c][1]==257 else "long"
    return ref.band(c)


def extra(c):
    g,m = EXTRA[c]
    rng = Random(202612290816+g+m*256)
    # Keep a shared suffix of equal codes only in the first 256 rows.
    # Complement selected columns to vary lookup addresses even there.
    cols = [bytes(m) for _ in range(16)]
    for j in range(g):
        x = rng.randrange(256)
        cols[(j+2)%16] = bytes(i^x for i in range(256))+bytes([x^(j&1)])+rng.randbytes(m-257)
    rhs = array("b",[rng.randrange(-128,128) for _ in range(512)])
    rhs[:4] = array("b",[-128,127,127,-128])
    frame = bytes(peel.sf.trio.frame_for(cols,rhs))
    row = peel.sf.trio.measure_case(c,band(c),frame,m,128)
    return dict({k:row[k] for k in jump.KEYS},band=band(c)),frame


def inputs(args,saved):
    for r in read(ref.ROOT/"cases.csv"):
        c = r["case"]
        if args.smoke and c not in SMOKE or int(saved[c,"prefix16"]["parts"]) not in GROUPS:
            continue
        words = None
        if not args.offline:
            words = peel.sf.raw_words(r,(FIXTURES/(c+".pmm1")).read_bytes())
        yield r,None if args.saved else words
    for c in EXTRA:
        if args.smoke and c not in SMOKE:
            continue
        r,data = extra(c)
        if not args.offline:
            f = FIXTURES/(c+".pmm1")
            if not f.exists():
                f.write_bytes(data)
            require(f.read_bytes()==data,"changed width case")
        yield r,peel.sf.raw_words(r,data)


def verify(jobs,rows):
    full = {(r["case"],r["method"]):r for r in rows if r["phase"]=="full"}
    keys = ("loads","stores","read_B","write_B","left_B","work_B","stack_read_B","stack_write_B",
            "dst_read_B","dst_write_B","work_read_B","work_write_B")
    for c in jobs:
        for original in ("word","turn","wide"):
            src = full[c,original+"-src"]
            for step,tag in enumerate(("sum","dag"),1):
                scheduled = full[c,original+"-"+tag]
                require(all(src[k]==scheduled[k] for k in keys),f"{c} {original} unmatched traffic")
                # Exactly 1 or 2 more branches selecting the schedule.
                require(int(scheduled["insns"])==int(src["insns"])+step,f"{c} {original} dispatch")
        for key in (*keys,"insns"):
            require(full[c,"copydag"][key]==full[c,"word-dag"][key],"duplicate order control")


def main(args):
    saved = {(p["case"],p["method"]):p for p in read(ref.ROOT/"plans.csv")}
    jobs,plans = {},[]
    for r,words in inputs(args,saved):
        c,m = r["case"],int(r["m"])
        plan,ordinary = peel.prepare(r,"prefix16",words,saved)
        if c in EXTRA:
            require(plan["parts"]==EXTRA[c][0] and ordinary["keys"]==256*plan["parts"],"group count")
        else:
            require(all(str(v)==saved[c,"prefix16"][k] for k,v in plan.items()),"partition drift")
        plans.append(plan)
        g = plan["parts"]
        base = ordinary["left_B"]
        pad = (g*m-base)%4
        tasks = {"word-rot":ref.fixed(r,"word-rot"),"track":dict(ordinary,method="track")}
        for name in NAMES[3:]:
            space = base+pad+(2*m if g==10 and name.startswith("wide") else 0)
            tasks[name] = dict(ordinary,method=name,left_B=space)
        jobs[c] = None,r,tasks
    require(len(jobs)==(len(SMOKE) if args.smoke else 38),"input roster")
    peel.run(ROOT,"slots",NAMES,jobs,plans,args)
    if not args.plan and not args.smoke:
        verify(jobs,read(ROOT/"arm/counts.csv"))


if __name__=="__main__":
    main(peel.options(__doc__,"slots",NAMES))
