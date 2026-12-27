"""Arbitrary two/three-hot rows, including a complete ARMv6 alphabet check."""
from argparse import ArgumentParser
from array import array
from hashlib import sha256
from itertools import chain, combinations, islice
from random import Random
from struct import pack_into
import sys

from armprobe.report import require
import factor_inputs
import row_paint
from row_compact import read
from row_match import FIXTURES
from row_order import output
from row_states_arm import measure
from row_zero_arm import DATA, inputs_for
from zeroprobe.build_probe import method_names

ROOT = DATA/"rows23"
NAMES = ("dense","direct-or-csr","ell","raw24","pred24","block4","split4","orbit19")
SIZES = (509,4096,15360)
PROFILES = ["all2","all3"]+[group+str(d) for d in (64,4,2) for group in ("front","spread")]


def make_frame(rows,rhs):
    m = len(rows)
    source = bytearray(128*m)
    answer = array("i")
    for i,row in enumerate(rows):
        for j in row:
            source[128*i+j] = 1
        answer.extend(sum(rhs[4*j+lane] for j in row) for lane in range(4))
    require(answer.itemsize==4 and len(rhs)==512,"32-bit outputs, four lanes")
    if sys.byteorder!="little":
        answer.byteswap()
    frame = bytearray(64)
    for part in (source,rhs.tobytes(),answer.tobytes()):
        frame.extend(part)
        frame.extend(bytes(-len(frame)%32))
    pack_into("<3I",frame,0,0x314d4d50,len(frame),1)
    pack_into("<4I",frame,32,len(frame)-32,m,128,4)
    return frame


def inspect(key,name,m,frame,write):
    left = frame[64:64+128*m]
    degree = [sum(left[i:i+128]) for i in range(0,len(left),128)]
    require(len(degree)==m and max(left)==1 and set(degree)<={2,3},"degree")
    grouped = [sum(1 for d in degree[i:i+4] if d==3) for i in range(0,m-3,4)]
    require(len(grouped)==m//4,"group count")
    full = frame[64:64+128*m+512]
    row = dict(case=key,profile=name,m=m,k=128,n=4,degree=0,nnz=sum(degree),
               triples=degree.count(3),extras=sum(grouped),blocks=sum(v!=0 for v in grouped),
               **{"t"+str(i):grouped.count(i) for i in range(5)},
               inputs=sha256(full).hexdigest(),answer=sha256(frame[64+len(full):64+len(full)+16*m]).hexdigest())
    factor_inputs.check(frame,row)
    if write:
        dest = FIXTURES/(key+".pmm1")
        if not dest.exists():
            dest.write_bytes(frame)
        require(dest.read_bytes()==frame,"fixture changed "+key)
    return row


def cases(write):
    old = inputs_for("fast",False)
    if write:
        FIXTURES.mkdir(exist_ok=True,parents=True)
        if any(not (FIXTURES/(n+".pmm1")).exists() for n in old):
            row_paint.archive(True)
    known = {r["case"]:r for r in read(ROOT/"cases.csv")} if not write else {}
    for key,(_,r) in old.items():
        if write:
            yield inspect(key,"prior",int(r["m"]),(FIXTURES/(key+".pmm1")).read_bytes(),False)
        else:
            require(known[key]["profile"]=="prior" and int(known[key]["m"])==int(r["m"]),"prior input")
            yield known[key]
    for m in SIZES:
        for d in (0,1,64,4,2):
            rng = Random(202612271300+100*m+d)
            t = (m+d//2)//d if d else 0
            rows = [tuple(sorted(rng.sample(range(128),2+(i<t)))) for i in range(m)]
            rhs = array("b",[-128,127,0,1]+[rng.randrange(-128,128) for _ in range(508)])
            profiles = ("all"+str(2+d),) if d<=1 else ("front"+str(d),"spread"+str(d))
            for j,name in enumerate(profiles):
                if j:
                    rng.shuffle(rows)
                r = inspect(f"rows23-{name}-{m}",name,m,make_frame(rows,rhs),write)
                require(r["triples"]==t and name in PROFILES,"population")
                yield r


def alphabet(write):
    # Independent sorted enumeration. All four lanes exercise the same
    # real loads: column index, a non-affine byte, and both signed extrema.
    if write:
        FIXTURES.mkdir(exist_ok=True,parents=True)
    stream = chain(combinations(range(128),2),combinations(range(128),3))
    rhs = array("b",[v for j in range(128) for v in (j,(73*j*j+17*j)%256-128,-128,127)])
    total = 0
    while rows:=list(islice(stream,16381)):
        yield inspect(f"rows23-check-{total}","check",len(rows),make_frame(rows,rhs),write)
        total += len(rows)
    require(total==349504,"full alphabet")


def shape(name,items):
    r = items[1]
    m,t,e,g = (int(r[k]) for k in ("m","triples","extras","blocks"))
    z = 2*m+t
    fixed = t in (0,m)
    sizes = {"dense":(128*m,1024),"direct-or-csr":(z if fixed else 2*z+4*m,0),
             "ell":((2+(t>0))*m,0 if fixed else 516),"raw24":(3*m,0),"pred24":(3*m,0),
             "block4":(8*(m//4)+4*g+3*(m%4),0),"split4":(8*(m//4)+e+3*(m%4),0),
             "orbit19":(12*(m//5)+3*(m%5),0)}
    return *sizes[name],0,0,0


def verify(jobs,names,counts,geometry=shape):
    require(len(counts)==2*len(jobs)*len(names),"counter coverage")
    for case,items in jobs.items():
        m = int(items[1]["m"])
        for name in names:
            left,work = geometry(name,items)[:2]
            for phase in ("setup","full"):
                r = counts[case,phase,name]
                for k,expected in (("m",m),("k",128),("left_B",left),("work_B",work),
                                   ("dst_read_B",0),("dst_write_B",16*m if phase=="full" else 0)):
                    require(int(r[k])==expected,f"{case} {name} {k} {r[k]} != {expected}")
                space = int(r["allocated_B"])
                require(int(r["insns"])>0 and (space>=left if phase=="setup" else space==0),"arena")
            r = counts[case,"full",name]
            if name!="dense":
                actual = (int(r["work_read_B"]),int(r["work_write_B"]))
                require(actual==((12*m,516) if work else (0,0)),f"{case} {name} work {actual}")
        require(shape("split4",items)[0]<=shape("block4",items)[0]<=3*m,"length order")


def main(args):
    require(not args.offline or args.check,"use --offline with --check")
    require(not (args.smoke and (args.check or args.alphabet)),"smoke uses guest and normal inputs")
    require(tuple(method_names("rows23"))==NAMES,"guest order")
    jobs = {r["case"]:(None,r) for r in (alphabet if args.alphabet else cases)(not args.offline)}
    require(len(jobs)==(22 if args.alphabet else 42),"input count")
    if args.smoke:
        jobs = {n:jobs[n] for n in ("tr-paint-plain-257","rows23-all2-509","rows23-all3-509",
                                    "rows23-front64-509","rows23-spread2-509")}
    dest = ROOT/"arm"/("alphabet.csv" if args.alphabet else "counts.csv")
    names = NAMES[2:] if args.alphabet else NAMES
    if args.offline:
        rows = read(dest)
        counts = {(r["case"],r["phase"],r["method"]):r for r in rows}
        require(len(counts)==len(rows),"duplicate record")
    else:
        counts,_,_ = measure(jobs,methods=names,replay=False,experiment="rows23",roster=NAMES,layout=shape)
    verify(jobs,names,counts)
    if not args.smoke:
        output(ROOT/("alphabet.csv" if args.alphabet else "cases.csv"),(v[1] for v in jobs.values()),args.check)
        output(dest,counts.values(),args.check)
    print(len(jobs),"inputs,",len(counts)//2,"verified products per boot order")


if __name__=="__main__":
    ap = ArgumentParser(description=__doc__)
    ap.add_argument("--smoke",action="store_true")
    ap.add_argument("--check",action="store_true")
    ap.add_argument("--offline",action="store_true")
    ap.add_argument("--alphabet",action="store_true")
    main(ap.parse_args())
