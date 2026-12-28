"""Alternating signed endpoints with shared singletons on the ARM1176."""
from array import array
from collections import Counter
from random import Random
import re

from armprobe.report import require
from row_compact import read
from row_order import output
from row_states_arm import measure
from row_peel_arm import options
from row_anchor_arm import materialize
from row_paths_arm import contents
import row_octets_arm as octets

ROOT = octets.ROOT.parent/"alternating"
NAMES = ("dense","direct-or-csr","word4","word-rot","index","single","runs","split","separate","shared")
LENGTHS = (8,4,2,1)
SIZES = (509,4093,12289)
BANDS = dict(public=14,columns=7,piece8=3,piece4=3,piece2=3,piece1=3)
SMOKE = {"corpus-uci-tic","corpus-mnist-6","alternating-piece8-509","alternating-piece1-509"}
WORK = {"index":0,"single":128,"runs":255,"split":255,"separate":508,"shared":380}


def permutation(width):
    return [32*q+4*width*(j//width)+u*width+j%width
            for q in range(4) for u in range(4) for j in range(8)]


def synth(m):
    rng = Random(202612281500+m)
    chosen = [[rng.randrange(4) for q in range(4)] for _ in range(m)]
    rng = Random(202612281600+m)
    ref = array("b",[-128,127]+[rng.randrange(-128,128) for _ in range(510)])
    answers,inputs = set(),set()
    for length in LENGTHS:
        perm = permutation(length)
        require(sorted(perm)==list(range(128)),"column permutation")
        b = array("b",[0]*512)
        for i,k in enumerate(perm):
            b[4*k:4*k+4] = ref[4*i:4*i+4]
        code = [sum(1<<perm[8*u+j] for j in range(8)) for u in range(16)]
        words = [sum(code[q*4+u] for q,u in enumerate(row)) for row in chosen]
        band = "piece"+str(length)
        r = materialize(f"alternating-{band}-{m}",band,words,b)
        require(r["minimum"]==r["maximum"]==32,"degree")
        answers.add(r["answer"])
        inputs.add(r["inputs"])
        yield r,words
    require(len(answers)==1 and len(inputs)==4,"not equivalent permutations")


def counts_for(x,k=128):
    endpoints = shortest = 0
    for part in re.finditer("1+",format(x,f"0{k}b")[::-1]):
        fee = 1 if part.start()==0 else 2
        endpoints += fee
        shortest += min(fee,len(part[0]))
    return endpoints,shortest


def describe(r,words):
    pairs = [counts_for(x) for x in words]
    return dict(r,runs=sum(x for x,y in pairs),terms=sum(y for x,y in pairs),
                largest=max(y for x,y in pairs),zeros=words.count(0))


def cases(smoke,offline):
    if offline:
        yield from read(ROOT/"cases.csv")
        return
    for r in read(octets.ROOT/"cases.csv"):
        if r["band"] in ("public","columns") and (not smoke or r["case"] in SMOKE):
            yield describe(r,contents(r)[0])
    for m in (SIZES[:1] if smoke else SIZES):
        for r,words in synth(m):
            if not smoke or r["case"] in SMOKE:
                yield describe(r,words)


def shape(name,items):
    if name in NAMES[:4]:
        return octets.shape(name,items)
    row = items[1]
    count = {"index":"nnz","single":"nnz","runs":"runs"}.get(name,"terms")
    size = (1+(name=="split"))*int(row["m"])+int(row[count])
    return size,8*WORK[name],0,0,0


def verify(jobs,counts):
    require(len(counts)==len(jobs)*len(NAMES)*2,"counter coverage")
    for c,items in jobs.items():
        row = items[1]
        m = int(row["m"])
        require(0<=int(row["terms"])<=min(int(row["nnz"]),int(row["runs"])) and
                int(row["largest"])<=85,"minimum and worst case")
        for name in NAMES:
            left,work = shape(name,items)[:2]
            for phase in ("setup","full"):
                r = counts[c,phase,name]
                expected = dict(m=m,k=128,left_B=left,work_B=work,dst_read_B=0,dst_write_B=0)
                if phase=="full":
                    expected.update(allocated_B=0,dst_write_B=16*m)
                    if name in WORK:
                        terms = left-m*(1+(name=="split"))
                        expected.update(work_write_B=work,work_read_B=0 if name=="index" else 8*terms)
                    if name in ("word4","word-rot"):
                        groups = 32 if name=="word4" else 16
                        expected.update(work_write_B=work,work_read_B=work+8*groups*(m-1))
                else:
                    require(int(r["allocated_B"])>=left,"missing plan")
                require(int(r["insns"])>0,"empty trace")
                for k,v in expected.items():
                    require(int(r[k])==v,f"{c} {name} {phase} {k}: got {r[k]}, expected {v}")
        a,b = (counts[c,"full",name] for name in ("separate","shared"))
        require(int(a["left_B"])==int(b["left_B"]) and int(a["work_B"])-int(b["work_B"])==1024
                and int(a["work_read_B"])==int(b["work_read_B"]),"identical codes")


def main(args):
    rows = list(cases(args.smoke,args.offline))
    jobs = {r["case"]:(None,r,{}) for r in rows}
    require(len(jobs)==len(rows),"duplicate case")
    if args.smoke:
        require(set(jobs)==SMOKE,"smoke cases")
    else:
        require(Counter(r["band"] for r in rows)==BANDS,"bands")
        for m in SIZES:
            controls = [r for r in rows if r["band"].startswith("piece") and int(r["m"])==m]
            require(len(controls)==4 and len({r["answer"] for r in controls})==1
                    and len({r["inputs"] for r in controls})==4,"permutation group")
        output(ROOT/"cases.csv",rows,args.check)
    if args.plan:
        return
    dest = ROOT/"arm/counts.csv"
    if args.offline:
        table = read(dest)
        counts = {(r["case"],r["phase"],r["method"]):r for r in table}
        require(len(counts)==len(table),"duplicate trace")
    else:
        counts,_,_ = measure(jobs,methods=NAMES,replay=False,experiment="alternating",roster=NAMES,layout=shape)
    verify(jobs,counts)
    if not args.smoke:
        output(dest,counts.values(),args.check)
    print("checked",len(counts)//2,"products per direction and",len(jobs),"matched table layouts")


if __name__=="__main__":
    main(options(__doc__,"alternating",NAMES))
