"""Rebuild all selectors from raw binary rows and frozen column recipes on the ARM1176."""
from collections import Counter
from hashlib import sha256
from struct import unpack_from

from armprobe.report import require
from row_compact import read
from row_match import FIXTURES
from row_order import output
from row_states_arm import measure
from row_peel_arm import options
import row_turns_arm as turns
import row_arbor_plan as host

ROOT = host.ROOT
NAMES = ("dense","direct-or-csr","word4","word-rot","index","shared","signed",*host.METHODS)
SMOKE = {"arbor-corpus-uci-tic","arbor-corpus-mnist-1","arbor-held-iid-4093","arbor-held-few-509"}


def jobs_for(smoke=False,offline=False):
    cases = read(ROOT/"cases.csv")
    recipes = read(ROOT/"recipes.csv")
    jobs = {}
    require(len(cases)==len(recipes)==42 and Counter(r["band"] for r in cases)==host.BANDS,"cases")
    for row,rec in zip(cases,recipes,strict=True):
        key = row["case"]
        require(rec["case"]==key=="arbor-"+row["source"] and key not in jobs,"case mismatch")
        raw = bytes.fromhex(rec["hex"])
        require(len(raw)==4*host.SIZE and sha256(raw).hexdigest()==row["recipe_sha"],"recipe digest")
        if not offline:
            data = (FIXTURES/(key+".pmm1")).read_bytes()
            m = int(row["m"])
            end = 64+128*m+512
            at = end+((16*m+31)&~31)
            require(len(data)==at+((4*m+31)&~31) and unpack_from("<I",data,48)[0]==len(raw)
                    and sha256(data[64:end]).hexdigest()==row["inputs"]
                    and sha256(data[end:end+16*m]).hexdigest()==row["answer"]
                    and data[at:at+len(raw)]==raw and not any(data[at+len(raw):]),"input layout")
        jobs[key] = (None,row,{})
    plans = read(ROOT/"plans.csv")
    for p in plans:
        job = jobs[p["case"]][2]
        require(p["method"] not in job,"duplicate plan")
        job[p["method"]] = p
    for _,r,book in jobs.values():
        require(tuple(book)==host.METHODS,"incomplete plans")
        y = book["hybrid"]
        m,n = int(r["m"]),int(y["kinds"])
        for name in ("narrow","lengths"):
            z = book[name]
            require(all(y[k]==z[k] for k in ("terms","negative","pairs","trees","differences","work_B","kinds")),
                    "changed hybrid")
        require(int(book["lengths"]["left_B"])==int(y["left_B"])+1+(2*n-m if n<=256 else 0),
                "dictionary size")
        require(int(y["left_B"])-m<=int(book["narrow"]["left_B"])<=int(y["left_B"]),"narrow length")
    if smoke:
        require(SMOKE<=set(jobs),"smoke inventory")
        return {c:t for c,t in jobs.items() if c in SMOKE}
    return jobs


def shape(name,items):
    if name in host.METHODS:
        p = items[2][name]
        return int(p["left_B"]),int(p["work_B"]),0,0,0
    return turns.shape(name,items)


def verify(jobs,counts):
    require(len(counts)==len(jobs)*len(NAMES)*2,"counter coverage")
    for c,items in jobs.items():
        _,row,plans = items
        m = int(row["m"])
        for name in NAMES:
            left,work = shape(name,items)[:2]
            for phase in ("setup","full"):
                r = counts[c,phase,name]
                expected = dict(m=m,k=128,left_B=left,work_B=work,dst_read_B=0,dst_write_B=0)
                if phase=="full":
                    expected.update(allocated_B=0,dst_write_B=16*m)
                    if name in plans:
                        p = plans[name]
                        u = 2*int(p["pairs"])+int(p["terms"])+(m if name=="center" else 0)
                        expected.update(work_write_B=work,work_read_B=8*u)
                    if name in ("shared","signed","index"):
                        terms = 0 if name=="index" else int(row["signed" if name=="signed" else "terms"])
                        expected.update(work_write_B=work,work_read_B=8*terms)
                    if name in ("word4","word-rot"):
                        groups = 32 if name=="word4" else 16
                        expected.update(work_write_B=work,work_read_B=work+8*groups*(m-1))
                else:
                    require(int(r["allocated_B"])>=left,"incomplete plan")
                require(int(r["insns"])>0,"empty trace")
                for k,v in expected.items():
                    require(int(r[k])==v,f"{c} {name} {phase} {k} got {r[k]}, expected {v}")


def main(args):
    jobs = jobs_for(args.smoke,args.offline)
    if args.plan:
        return
    dest = ROOT/"arm/counts.csv"
    if args.offline:
        table = read(dest)
        counts = {(r["case"],r["phase"],r["method"]):r for r in table}
        require(len(counts)==len(table),"duplicate trace")
    else:
        counts,_,_ = measure(jobs,methods=NAMES,replay=False,experiment="arbor",roster=NAMES,layout=shape)
    verify(jobs,counts)
    if not args.smoke:
        output(dest,counts.values(),args.check)
    print("verified",len(counts)//2,"products per direction, selector sizes and signed table traffic")


if __name__=="__main__":
    main(options(__doc__,"arbor",NAMES))
