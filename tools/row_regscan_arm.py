"""Check ARM1176 readers with identical dictionaries and order, including odd row tails."""
from array import array
from random import Random

from armprobe.report import require
from row_compact import read
from row_match import FIXTURES
import row_peel_arm as peel
import row_jump_arm as jump

ROOT = peel.ROOT.parent/"regscan"
NAMES = tuple("direct-or-csr fast4 rot8 peel16 track word4 word8 word-rot prefix16 live original bytes pad word turn wide copyturn".split())
WIDTHS = tuple(f"regscan-{g:02}" for g in range(1,17))
SMOKE = (*peel.SMOKE,*WIDTHS)


def band(c):
    return "width" if c in WIDTHS else jump.band(c)


def synthetic(g):
    # At 256 repeated byte patterns the first eight active columns fill
    # the table. The 257th row breaks every adjacent-byte dependency.
    # Random continuations exercise different addresses, including ID 255.
    m = 1021+(g//4)%4
    rng = Random(202612290800+g)
    cols = [bytes(m) for _ in range(16)]
    for j in range(g):
        cols[(j+2)%16] = bytes(range(256))+bytes([j&1])+rng.randbytes(m-257)
    rhs = array("b",[x for _ in range(128) for x in (-128,127,rng.randrange(-128,128),rng.randrange(-128,128))])
    return m,bytes(peel.sf.trio.frame_for(cols,rhs))


def examples(args):
    for row in read(peel.ROOT/"cases.csv"):
        c = row["case"]
        if args.smoke and c not in SMOKE:
            continue
        r = dict({k:row[k] for k in jump.KEYS},band=band(c))
        words = None if args.offline else peel.sf.raw_words(r,(FIXTURES/(c+".pmm1")).read_bytes())
        yield r,words
    for g,c in enumerate(WIDTHS,1):
        m,data = synthetic(g)
        if not args.offline:
            f = FIXTURES/(c+".pmm1")
            if not f.is_file():
                f.write_bytes(data)
            require(f.read_bytes()==data,"synthetic input changed")
        row = peel.sf.trio.measure_case(c,band(c),data,m,128)
        r = dict({k:row[k] for k in jump.KEYS},band=band(c))
        yield r,peel.sf.raw_words(r,data)


def fixed(r,method):
    width = 4 if method=="word4" else 8
    groups,m = 128//width,int(r["m"])
    slots = groups*(1<<width)
    return dict(case=r["case"],method=method,groups=groups,keys=slots,words=slots,
                pitch=1<<width,left_B=16*m,work_B=8*slots,
                work_read_B=8*(slots+groups*(m-1)),work_write_B=8*slots)


def main(args):
    ref = {(p["case"],p["method"]):p for p in read(peel.ROOT/"plans.csv")}
    legacy = {(r["case"],r["method"]):r for r in read(peel.ROOT/"arm/work.csv")}
    jobs,plans = {},[]
    for r,words in examples(args):
        c,m = r["case"],int(r["m"])
        old = c not in WIDTHS
        if old and args.saved:
            words = None
        base,left = peel.prepare(r,"peel16",words,ref)
        prefix,short = peel.prepare(r,"prefix16",words,ref)
        groups = short["groups"]
        if old:
            for p in (base,prefix):
                require(all(str(v)==ref[c,p["method"]][k] for k,v in p.items()),"scalar partition drift")
            live = peel.legacy(r,legacy,["live"])["live"]
        else:
            require(groups==int(c[-2:]) and short["keys"]==256*groups,"full tables")
            _,rows = peel.sf.intervals(r,words,"live",{})
            _,live = peel.sf.schedule(r,"live",*peel.sf.solve(rows,1))
        plans.extend((base,prefix))
        tasks = {"peel16":left,"track":dict(short,method="track")}
        for name in NAMES[5:8]:
            tasks[name] = fixed(r,name)
        tasks.update(prefix16=short,live=live)
        pad = (groups*m-short["left_B"])%4
        for name in NAMES[10:]:
            extra = 0 if name in ("original","bytes") else pad
            if name=="wide" and groups==10:
                extra += 2*m
            tasks[name] = dict(short,method=name,left_B=short["left_B"]+extra)
        jobs[c] = None,r,tasks
        print(c,groups,"tables",flush=True)
    require(len(jobs)==(len(SMOKE) if args.smoke else 46),"case roster")
    peel.run(ROOT,"regscan",NAMES,jobs,plans,args)
    if args.smoke or args.plan:
        return
    rows = {(r["case"],r["method"]):r for r in read(ROOT/"arm/counts.csv") if r["phase"]=="full"}
    for c,(_,_,tasks) in jobs.items():
        for name in NAMES[10:]:
            for k in ("work_B","work_read_B","work_write_B","dst_write_B"):
                require(rows[c,name][k]==rows[c,"track"][k],"table or output traffic")
        for a,b in (("turn","copyturn"),("word4","fast4"),("word-rot","rot8")):
            for k in ("insns","loads","stores","left_B","work_B","work_read_B","work_write_B"):
                require(rows[c,a][k]==rows[c,b][k],f"{c} {a} {b} control changed {k}")


if __name__=="__main__":
    main(peel.options(__doc__,"regscan",NAMES))
