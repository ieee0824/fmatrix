"""Count packing and product separately for the first-product experiment."""
from array import array
from collections import Counter
from random import Random

from armprobe.report import require
from row_compact import read
from row_order import output
from row_states_arm import measure
from row_peel_arm import options
import row_a32_plan as ref
import row_strips_arm as strips

ROOT = ref.ROOT.parent/"octets"
NAMES = ("dense","direct-or-csr","fast4","fast8","rot8","go4","word4","word8","word-rot")
BASELINE = {"go4":"fast4","word4":"fast4","word8":"fast8","word-rot":"rot8"}
SMOKE = {"corpus-uci-tic","octets-random-509"}
BANDS = dict(public=14,columns=7,four=3,random=3)


def synth(m):
    rng = Random(2026122800+m)
    four = [sum(1<<(32*g+rng.randrange(32)) for g in range(4)) for _ in range(m)]
    random = [rng.getrandbits(128) for _ in range(m)]
    rng = Random(2026122900+m)
    rhs = array("b",[-128,127]+[rng.randrange(-128,128) for _ in range(510)])
    for band,words in (("four",four),("random",random)):
        yield ref.hot.ac.materialize(f"octets-{band}-{m}",band,words,rhs)


def cases(smoke,offline):
    if offline:
        yield from read(ROOT/"cases.csv")
        return
    for r in read(ref.ROOT/"cases.csv"):
        if r["band"] in ("public","columns") and (not smoke or r["case"] in SMOKE):
            ref.hot.contents(r)
            yield r
    for m in ((509,) if smoke else (509,4093,12289)):
        for r in synth(m):
            if not smoke or r["case"] in SMOKE:
                yield r


def shape(name,items):
    base = BASELINE.get(name,name)
    kind = {"fast4":"lut4","fast8":"lut8","rot8":"lut8"}.get(base,base)
    return strips.shape(kind,items)


def verify(jobs,counts):
    require(len(counts)==len(jobs)*len(NAMES)*2,"counter coverage")
    for c,items in jobs.items():
        m = int(items[1]["m"])
        for name in NAMES:
            left,work = shape(name,items)[:2]
            for phase in ("setup","full"):
                r = counts[c,phase,name]
                expected = dict(m=m,k=128,left_B=left,work_B=work,dst_read_B=0,dst_write_B=0)
                if phase=="full":
                    expected.update(allocated_B=0,dst_write_B=16*m)
                    if name not in NAMES[:2]:
                        groups = 32 if BASELINE.get(name,name)=="fast4" else 16
                        expected.update(work_write_B=work,work_read_B=work+8*groups*(m-1))
                else:
                    require(int(r["allocated_B"])>=left,"incomplete plan")
                require(int(r["insns"])>0,"empty trace")
                for k,v in expected.items():
                    require(int(r[k])==v,f"{c} {name} {phase} {k} got {r[k]}, expected {v}")
            if name in BASELINE:
                for k in ("insns","loads","stores","read_B","write_B","work_read_B","work_write_B"):
                    require(counts[c,"full",name][k]==counts[c,"full",BASELINE[name]][k],
                            f"changed execution {c} {name} {k}")


def main(args):
    rows = list(cases(args.smoke,args.offline))
    jobs = {r["case"]:(None,r,{}) for r in rows}
    require(len(rows)==len(jobs),"duplicate input")
    if args.smoke:
        require(set(jobs)==SMOKE,"smoke cases")
    else:
        require(Counter(r["band"] for r in rows)==BANDS,"bands")
        output(ROOT/"cases.csv",rows,args.check)
    if args.plan:
        return
    dest = ROOT/"arm/counts.csv"
    if args.offline:
        table = read(dest)
        counts = {(r["case"],r["phase"],r["method"]):r for r in table}
        require(len(counts)==len(table),"duplicate trace")
    else:
        counts,_,_ = measure(jobs,methods=NAMES,replay=False,experiment="octets",roster=NAMES,layout=shape)
    verify(jobs,counts)
    if not args.smoke:
        output(dest,counts.values(),args.check)
    print("checked",len(counts)//2,"products per direction and",4*len(jobs),"matched scan pairs")


if __name__ == "__main__":
    main(options(__doc__,"octets",NAMES))
