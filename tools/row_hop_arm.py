"""One- and two-cursor ARMv6 subset tables, checked against a dense answer in both orders."""
from argparse import ArgumentParser
from array import array
from hashlib import sha256
from random import Random

from armprobe.report import require
from row_compact import read
from row_match import FIXTURES
from row_order import output
from row_states_arm import measure
from row_strips_arm import MASKS, binary_frame
import row_trios_arm as ref
from zeroprobe.build_probe import method_names

ROOT = ref.ROOT.parent/"hop"
NAMES = ("fast4","fast8","step4","step6","step7","step8","lead4","lead6","lead7","lead8",
         "hop4","hop6","hop7","pair4","pair6","pair7","addr4","addr6","addr7","addr8")


def record(case,band,m,frame):
    boundary = 64+128*m
    rhs_end = boundary+512
    degrees = [sum(frame[i:i+128]) for i in range(64,boundary,128)]
    return dict(case=case,band=band,m=m,k=128,degree=0,minimum=min(degrees),maximum=max(degrees),nnz=sum(degrees),
                inputs=sha256(frame[64:rhs_end]).hexdigest(),
                answer=sha256(frame[rhs_end:rhs_end+16*m]).hexdigest())


def records(offline,smoke):
    keep = ("tr-paint-sorted-","tr-paint-shuffled-","strips-uniform-","strips-alternating-",
            "strips-spike-","strips-full-","trios-linked-","trios-loose-")
    for r in read(ref.ROOT/"cases.csv"):
        name = r["case"]
        if not name.startswith(keep) or (smoke and name not in ("tr-paint-sorted-257","strips-uniform-509")):
            continue
        old = {k:v for k,v in r.items() if k not in ("single","pair","triple")}
        if not offline:
            frame = (FIXTURES/(name+".pmm1")).read_bytes()
            rebuilt = record(name,r["band"],int(r["m"]),frame)
            require({k:str(v) for k,v in rebuilt.items()}==old,"changed data "+name)
        yield old
    for m in ((257,) if smoke else (257,4093,15361)):
        rng = Random(202612280200+m)
        data = b"".join(MASKS[x] for x in rng.randbytes(16*m))
        rhs = array("b",[-128,127]+[rng.randrange(-128,128) for _ in range(510)])
        frame = binary_frame(m,data,rhs)
        name = "hop-random-"+str(m)
        if not offline:
            path = FIXTURES/(name+".pmm1")
            if not path.exists():
                path.write_bytes(frame)
            require(path.read_bytes()==frame,"changed case "+name)
        yield record(name,"random",m,frame)


def shape(name,items):
    width = int(name[-1])
    m = int(items[1]["m"])
    sizes = [1<<min(width,128-x) for x in range(0,128,width)]
    stride = 16 if name.startswith("fast") else len(sizes)*(2 if name.startswith("addr") else 1)
    return m*stride,8*sum(sizes),0,0,0


def verify(jobs,counts,names=NAMES,layout=shape):
    require(len(counts)==2*len(jobs)*len(names),"counter count")
    for case,items in jobs.items():
        m = int(items[1]["m"])
        for name in names:
            width = int(name[-1])
            left,work = layout(name,items)[:2]
            ng = 127//width+1
            for phase in ("setup","full"):
                x = counts[case,phase,name]
                exp = dict(m=m,k=128,left_B=left,work_B=work,dst_read_B=0,dst_write_B=0)
                if phase=="full":
                    # First entry in each group is zero; every later entry
                    # requires one prior read. Then read ng entries per row.
                    exp.update(work_write_B=work,work_read_B=work-8*ng+8*ng*m,dst_write_B=16*m,allocated_B=0)
                else:
                    require(int(x["allocated_B"])>=left,"missing plan")
                for key,value in exp.items():
                    require(int(x[key])==value,f"{case} {phase} {name} {key}: {x[key]} vs {value}")
                require(int(x["insns"])>0,"empty interval")


def main(args):
    require(not args.offline or args.check,"--offline needs --check")
    require(not (args.smoke and args.check),"smoke uses guest")
    require(tuple(method_names("hop"))==NAMES,"guest order")
    jobs = {r["case"]:(None,r) for r in records(args.offline,args.smoke)}
    require(len(jobs)==(3 if args.smoke else 27),"cases")
    dest = ROOT/"arm/counts.csv"
    if args.offline:
        rows = read(dest)
        counts = {(r["case"],r["phase"],r["method"]):r for r in rows}
        require(len(rows)==len(counts),"duplicate counters")
    else:
        counts,_,_ = measure(jobs,methods=NAMES,replay=False,experiment="hop",roster=NAMES,layout=shape)
    verify(jobs,counts)
    if not args.smoke:
        output(ROOT/"cases.csv",(r for _,r in jobs.values()),args.check)
        output(dest,counts.values(),args.check)
    print("checked",len(counts)//2,"products per order")


if __name__=="__main__":
    cli = ArgumentParser(description=__doc__)
    for opt in ("--check","--offline","--smoke"):
        cli.add_argument(opt,action="store_true")
    main(cli.parse_args())
