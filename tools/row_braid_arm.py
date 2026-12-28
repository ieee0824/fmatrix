"""Prepack the right operand in the order induced by byte transposition."""
from collections import Counter

from armprobe.report import require
from row_compact import read
from row_order import output
from row_states_arm import measure
from row_peel_arm import options
from row_paths_arm import contents
import row_opening_arm as op

ROOT = op.ROOT.parent/"braid"
NAMES = ("dense","borrow","word4","stream4","stream8","sparse","fold32","issue32","carry32",
         "flat4","pipe4","pipe65","pipe64","pipe67","pipe74")
BORROWED = ("borrow",)+NAMES[3:]
WIDTHS = {"flat4":(4,)*8,"pipe4":(4,)*8,"pipe65":(5,)*4+(6,6),"pipe64":(4,4)+(6,)*4,
          "pipe67":(6,6,6,7,7),"pipe74":(4,7,7,7,7)}
SPARSE = NAMES[6:9]

# Register counts from this exact guest. Slopes omit nonzero terms and
# the extra CLZ per nonempty block, which are verified separately below.
PRICES = {"fold32":(205,313,87),"issue32":(205,312,87),"carry32":(205,313,87),
          "flat4":(203,4464,218),"pipe4":(203,4466,218),"pipe65":(205,7521,190),
          "pipe64":(201,8290,188),"pipe67":(203,12109,171),"pipe74":(202,14029,170)}


def cases(smoke,offline):
    if offline:
        yield from read(ROOT/"cases.csv")
        return
    for r in op.octets.cases(smoke,False):
        words = contents(r)[0]
        blocks = sum(bool((x>>j)&0xffffffff) for x in words for j in range(0,128,32))
        yield dict(r,nonempty32=blocks)


def shape(name,items):
    if name in op.NAMES:
        return op.shape(name,items)
    m = int(items[1]["m"])
    work = 512 if name in SPARSE else sum(32<<w for w in WIDTHS[name])
    return 128*m,work,0,0,0


def verify(jobs,counts):
    require(len(counts)==len(jobs)*len(NAMES)*2,"counter coverage")
    for c,items in jobs.items():
        m,z,ne = (int(items[1][s]) for s in ("m","nnz","nonempty32"))
        require(0<=ne<=min(4*m,z) and z<=32*ne,"nonempty 32-column groups")
        for name in NAMES:
            left,work = shape(name,items)[:2]
            for phase in ("setup","full"):
                r = counts[c,phase,name]
                expected = dict(m=m,k=128,left_B=left,work_B=work,dst_read_B=0,dst_write_B=0)
                if name in PRICES:
                    setup,base,slope = PRICES[name]
                    per_bit = 6*z if name in SPARSE else 0
                    extra = ne if name=="carry32" else 0
                    expected["insns"] = setup if phase=="setup" else base+slope*m+per_bit+extra
                if phase=="full":
                    expected.update(allocated_B=0,dst_write_B=16*m)
                    if name in SPARSE:
                        expected.update(work_write_B=512,work_read_B=4*z)
                    if name in WIDTHS or name in op.GROUPS:
                        groups = 4*len(WIDTHS[name]) if name in WIDTHS else op.GROUPS[name]
                        expected.update(work_write_B=work,work_read_B=work+8*groups*(m-1))
                else:
                    size = int(r["allocated_B"])
                    if name in BORROWED:
                        require(0<=size<256,"borrowed storage")
                    else:
                        require(size>=left,"missing plan")
                require(int(r["insns"])>0,"empty trace")
                for k,v in expected.items():
                    require(int(r[k])==v,f"{c} {name} {phase} {k} got {r[k]}, expected {v}")


def main(args):
    rows = list(cases(args.smoke,args.offline))
    jobs = {r["case"]:(None,r,{}) for r in rows}
    require(len(jobs)==len(rows),"duplicate case")
    if args.smoke:
        require(set(jobs)==op.octets.SMOKE,"smoke cases")
    else:
        require(Counter(r["band"] for r in rows)==op.octets.BANDS,"bands")
        for a,b in zip(read(op.ROOT/"cases.csv"),rows,strict=True):
            require(all(v==str(b[k]) for k,v in a.items()),"input drift")
        output(ROOT/"cases.csv",rows,args.check)
    if args.plan:
        return
    dest = ROOT/"arm/counts.csv"
    if args.offline:
        table = read(dest)
        counts = {(r["case"],r["phase"],r["method"]):r for r in table}
        require(len(counts)==len(table),"duplicate trace")
    else:
        counts,_,_ = measure(jobs,methods=NAMES,replay=False,experiment="braid",roster=NAMES,layout=shape,
                             borrowed=BORROWED)
    verify(jobs,counts)
    if not args.smoke:
        output(dest,counts.values(),args.check)
    print("verified",len(counts)//2,"products in both orders and all transposed accesses")


if __name__=="__main__":
    main(options(__doc__,"braid",NAMES))
