"""Run the uncapped projection solver and signed-byte products on ARM1176."""
from argparse import ArgumentParser
from array import array
from random import Random

from armprobe.report import require
from row_compact import read
import row_corpus128_arm as corpus
from row_match import FIXTURES
from row_order import output
from row_states_arm import measure
from row_strips_arm import binary_frame, MASKS, placement
import row_widekeys as ref
from zeroprobe.build_probe import method_names

NAMES = ("direct-or-csr","fast4","rot8","active3","wide3","wide4","wide","inherit")
ROOT = ref.ROOT
SMOKE = ("corpus-uci-balance","corpus-uci-chess","corpus-mnist-6")


def schedule(r,name,p):
    sizes = list(map(int,p["sizes"].split()))
    cover = [list(map(int,g.split("+"))) for g in p["cover"].split()]
    n,m,ng = int(p["n"]),int(p["m"]),len(cover)
    require(sorted(i for g in cover for i in g)==corpus.ids(r),"changed source IDs")
    keys = sum(sizes)
    masks = sum(y*len(x) for x,y in zip(cover,sizes,strict=True))
    require(int(p["fee"])==6*m*ng+12*masks+keys,"fee")
    words,pitch,_ = placement(sizes,"weave")
    return dict(case=r["case"],method=name,groups=ng,keys=keys,words=words,pitch=pitch,
                left_B=5+4*ng+masks+ng*m,work_B=8*words+256*max(map(len,cover)),
                work_read_B=8*(30*n+2*masks+ng*m),work_write_B=8*(32*n+keys))


def controls(smoke,first):
    plans = {(r["case"],int(r["cap"])):r for r in read(ROOT/"plans.csv") if r["mode"]=="ops"}
    for r in read(corpus.ROOT/"cases.csv"):
        case = r["case"]
        if smoke and case not in SMOKE:
            continue
        schedules = {k:schedule(r,k,plans[case,limit]) for k,limit in zip(NAMES[3:],(3,3,4,16,16),strict=True)}
        if first:
            del schedules["inherit"]
        yield case,(None,r,schedules)


def verify(jobs,counts,names,layout=corpus.signed.shape):
    require(len(counts)==2*len(jobs)*len(names),"missing interval")
    for case,items in jobs.items():
        m = int(items[1]["m"])
        for name in names:
            left,work = layout(name,items)[:2]
            for phase in ("setup","full"):
                x = counts[case,phase,name]
                expected = dict(m=m,k=128,left_B=left,work_B=work,dst_read_B=0,dst_write_B=0)
                if phase=="full":
                    expected.update(allocated_B=0,dst_write_B=16*m)
                    if name in items[2]:
                        expected.update({k:items[2][name][k] for k in ("work_read_B","work_write_B")})
                    elif name in ("fast4","rot8"):
                        expected.update(work_read_B=work+8*(128//int(name[-1]))*(m-1),work_write_B=work)
                else:
                    require(int(x["allocated_B"])>=left,"missing plan")
                require(int(x["insns"])>0,"zero instructions")
                for k,v in expected.items():
                    require(int(x[k])==v,f"{case} {phase} {name} {k}: {x[k]} != {v}")


def stress():
    rng = Random(2026122822)
    for width in range(1,17):
        count = 256 if width==4 else 5
        length = 2*count
        data = bytearray()
        keep = sorted(rng.sample(range(16),width))
        for i in range(length):
            row = [0]*16
            for g in keep:
                row[g] = ((i%count)+123*g)&255
            data.extend(b"".join(MASKS[x] for x in row))
        name = "widekeys-all-"+str(width)
        dest = FIXTURES/(name+".pmm1")
        rhs = array("b",[-128,127]+[rng.randrange(-128,128) for _ in range(510)])
        binary = binary_frame(length,data,rhs)
        if not dest.exists():
            dest.write_bytes(binary)
        require(dest.read_bytes()==binary,"changed stress input")
        r = dict(case=name,m=length,k=128,degree=0,nnz=sum(data),minimum=0,maximum=128,
                 active=" ".join(str(int(i in keep)) for i in range(16)))
        p = dict(n=width,m=length,fee=6*length+(12*width+1)*count,sizes=str(count),
                 cover="+".join(map(str,keep)))
        yield name,(None,r,{name:schedule(r,name,p) for name in NAMES[-2:]})


def main(args):
    require(not args.offline or args.check,"--offline needs --check")
    require(not args.check or not (args.smoke or args.stress),"smoke/stress run the guest")
    require(tuple(method_names("widekeys"))==NAMES,"method order")
    require(not args.first or args.offline,"--first checks the frozen initial roster offline")
    jobs = dict(stress() if args.stress else controls(args.smoke,args.first))
    names = NAMES[-2:] if args.stress else NAMES[:-1] if args.first else NAMES
    require(len(jobs)==(16 if args.stress else 3 if args.smoke else 14),"cases")
    dest = ROOT/("arm-first" if args.first else "arm")/"counts.csv"
    if args.offline:
        raw = read(dest)
        counts = {(r["case"],r["phase"],r["method"]):r for r in raw}
        require(len(counts)==len(raw),"duplicate record")
    else:
        counts,_,_ = measure(jobs,methods=names,replay=False,experiment="widekeys",roster=NAMES,
                             layout=corpus.signed.shape)
    verify(jobs,counts,names)
    if not args.first:
        for case in jobs:
            rows = [counts[case,"full",method] for method in NAMES[-2:]]
            for field in ("insns","left_B","work_B","work_read_B","work_write_B"):
                require(rows[0][field]==rows[1][field],"rank inheritance changed product "+field)
    if not (args.stress or args.smoke):
        output(dest.with_name("work.csv"),(p for _,_,plans in jobs.values() for p in plans.values()),args.check)
        output(dest,counts.values(),args.check)
    print("checked",len(counts)//2,"ARM products per direction")


if __name__=="__main__":
    cli = ArgumentParser(description=__doc__)
    for opt in ("--check","--smoke","--stress","--offline","--first"):
        cli.add_argument(opt,action="store_true")
    main(cli.parse_args())
