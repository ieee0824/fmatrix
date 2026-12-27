"""The same exact plan from six methods of counting one-, two-, and three-way keys."""
from argparse import ArgumentParser
from array import array
from random import Random
from struct import pack_into
import sys

from armprobe.report import require
from row_compact import read
from row_match import FIXTURES
from row_order import output
from row_strips_arm import MASKS
from row_states_arm import measure
import row_trios_arm as ref
import row_six_balanced as six
import row_seven_switches as seven
import row_eight_switches as eight
import row_ten_switches as ten
from zeroprobe.build_probe import method_names

ROOT = ref.ROOT.parent/"census"
NAMES = ("hash","rules","bits","fan","gate","unique")


def switches():
    fixed,parts,_ = six.family()
    yield 6,[fixed+[r for block in parts for r in block[b]] for b in (0,1)]
    fixed,parts,_ = seven.family(seven.cyclic)
    yield 7,[fixed+[r for block in parts for r in block[b]] for b in (0,1)]
    parts = eight.family()
    yield 8,[eight.matrix(*parts,mask) for mask in (0,(1<<56)-1)]
    plan = ten.prepare()
    yield 10,[ten.matrix(plan,mask) for mask in (0,(1<<120)-1)]


def frame_for(rows,rhs):
    m,k = len(rows),8*len(rows[0])
    left = b"".join(MASKS[v] for row in rows for v in row)
    expected = array("i")
    for j in range(0,len(left),k):
        cols = [i for i,b in enumerate(left[j:j+k]) if b]
        expected.extend(sum(rhs[4*i+d] for i in cols) for d in range(4))
    if sys.byteorder!="little":
        expected.byteswap()
    frame = bytearray(64)
    # Keep digests on the logical arrays, excluding wire alignment.
    logical = bytearray(64)
    for field in (left,rhs.tobytes(),expected.tobytes()):
        frame.extend(field)
        frame.extend(bytes(-len(frame)%32))
        logical.extend(field)
    pack_into("<3I",frame,0,0x314d4d50,len(frame),1)
    pack_into("<4I",frame,32,len(frame)-32,m,k,4)
    return frame,logical


def records(offline,smoke):
    keep = ("tr-paint-sorted-","tr-paint-shuffled-","strips-uniform-","strips-spike-",
            "strips-alternating-","strips-full-","trios-linked-","trios-loose-","trios-three-","trios-four-")
    for r in read(ref.ROOT/"cases.csv"):
        name = r["case"]
        if not name.startswith(keep) or (smoke and name not in ("tr-paint-sorted-257","strips-uniform-509",
                                                                "trios-linked-509","trios-three-4112")):
            continue
        if not offline:
            frame = (FIXTURES/(name+".pmm1")).read_bytes()
            orig = ref.measure_case(name,r["band"],frame,int(r["m"]),int(r["k"]))
            require({k:str(v) for k,v in orig.items()}==r,"changed input "+name)
        yield r
    for n,matrices in switches():
        rng = Random(202612280140+n)
        rhs = array("b",[-128,127]+[rng.randrange(-128,128) for _ in range(32*n-2)])
        for repeat in ((1,) if smoke else (1,16)):
            for state,rows in enumerate(matrices):
                name = f"census-{n}-{'on' if state else 'off'}-{257*repeat}"
                frame,logical = frame_for(rows*repeat,rhs)
                r = ref.measure_case(name,"toggle",logical,257*repeat,8*n)
                require(set(map(int,r["triple"].split()))=={257-state},"support "+name)
                if not offline:
                    dest = FIXTURES/(name+".pmm1")
                    if not dest.exists():
                        dest.write_bytes(frame)
                    require(dest.read_bytes()==frame,"changed input "+name)
                yield r


def layout(name,items):
    p = items[2]
    return p["left_B"],p["work_B"],0,0,0


def verify(jobs,counts):
    require(len(counts)==2*len(jobs)*len(NAMES),"counter count")
    for name,(_,r,p) in jobs.items():
        m,k = int(r["m"]),int(r["k"])
        for phase in ("setup","full"):
            full = phase=="full"
            expect = dict(m=m,k=k,left_B=p["left_B"],work_B=p["work_B"],dst_read_B=0,dst_write_B=16*m if full else 0)
            if full:
                expect.update(work_read_B=p["work_read_B"],work_write_B=p["work_write_B"],allocated_B=0)
            for method in NAMES:
                row = counts[name,phase,method]
                for field,value in expect.items():
                    require(int(row[field])==value," ".join((name,phase,method,field)))
                require(int(row["insns"])>0,"empty interval")
                if not full:
                    require(int(row["allocated_B"])>=p["left_B"],"missing plan")
                for field in (("insns","loads","stores","read_B","write_B") if full else ("allocated_B",)):
                    require(int(row[field])==int(counts[name,phase,"hash"][field]),"different "+name+" "+phase+" "+method+" "+field)


def main(args):
    require(not args.offline or args.check,"--offline needs --check")
    require(not (args.smoke and args.check),"smoke uses guest")
    require(tuple(method_names("census"))==NAMES,"roster")
    jobs = {}
    for r in records(args.offline,args.smoke):
        p = ref.solve(r,"ops",ref.unpack(r))
        jobs[r["case"]] = (None,r,p)
    require(len(jobs)==(12 if args.smoke else 46),"case count")
    print("reconstructed",len(jobs),"cases",flush=True)
    dest = ROOT/"arm/counts.csv"
    if args.offline:
        rows = read(dest)
        counts = {(r["case"],r["phase"],r["method"]):r for r in rows}
        require(len(rows)==len(counts),"duplicate counters")
    else:
        counts,_,_ = measure(jobs,methods=NAMES,replay=False,experiment="census",roster=NAMES,layout=layout)
    verify(jobs,counts)
    if not args.smoke:
        output(ROOT/"cases.csv",(r for _,r,_ in jobs.values()),args.check)
        output(ROOT/"plans.csv",(p for _,_,p in jobs.values()),args.check)
        output(dest,counts.values(),args.check)
    print("verified",len(counts)//2,"products per direction")


if __name__=="__main__":
    cli = ArgumentParser(description=__doc__)
    for opt in ("--check","--offline","--smoke"):
        cli.add_argument(opt,action="store_true")
    main(cli.parse_args())
