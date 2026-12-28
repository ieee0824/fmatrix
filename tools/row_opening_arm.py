"""Check one-pass binary validation, fused lookup and saved codes in both boot orders."""
from collections import Counter

from armprobe.report import require
from row_compact import read
from row_order import output
from row_states_arm import measure
from row_peel_arm import options
import row_octets_arm as octets

ROOT = octets.ROOT.parent/"opening"
NAMES = ("dense","borrow","direct-or-csr","word4","word8","word-rot","index","stream4","keep4","stream8","sparse")
BORROWED = ("borrow","stream4","keep4","stream8","sparse")
GROUPS = {"word4":32,"word8":16,"word-rot":16,"stream4":32,"keep4":32,"stream8":16}


def shape(name,items):
    row = items[1]
    m = int(row["m"])
    if name=="index":
        return m+int(row["nnz"]),0,0,0,0
    if name=="sparse":
        return 128*m,0,0,0,0
    if name in ("stream4","stream8","keep4"):
        return (144 if name=="keep4" else 128)*m,32768 if name=="stream8" else 4096,0,0,0
    return octets.shape("dense" if name=="borrow" else name,items)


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
                    # Instruction counts of this exact guest, before setup.
                    priced = {"borrow":986+444*m,"dense":986+444*m,
                              "stream4":4629+251*m,"keep4":4633+283*m,
                              "stream8":26100+171*m,"sparse":136+164*m+7*int(items[1]["nnz"])}
                    if name in priced:
                        expected.update(insns=priced[name])
                    if name in GROUPS:
                        expected.update(work_write_B=work,work_read_B=work+8*GROUPS[name]*(m-1))
                    if not work:
                        expected.update(work_write_B=0,work_read_B=0)
                else:
                    size = int(r["allocated_B"])
                    if name in ("stream4","stream8","sparse"):
                        expected.update(insns=153)
                    if name=="borrow":
                        expected.update(insns=887)
                    if name in BORROWED:
                        require(0<=size-(left-128*m)<256,"borrowed storage")
                    else:
                        require(size>=left,"missing plan")
                require(int(r["insns"])>0,"empty trace")
                for k,v in expected.items():
                    require(int(r[k])==v,f"{c} {name} {phase} {k} got {r[k]}, expected {v}")
        for k in ("insns","loads","stores","read_B","write_B","work_read_B","work_write_B"):
            require(counts[c,"full","dense"][k]==counts[c,"full","borrow"][k],"changed dense product")
        delta = int(counts[c,"full","keep4"]["write_B"])-int(counts[c,"full","stream4"]["write_B"])
        require(delta==16*m,"encoding traffic")


def main(args):
    rows = list(octets.cases(args.smoke,args.offline))
    jobs = {r["case"]:(None,r,{}) for r in rows}
    require(len(jobs)==len(rows),"duplicate case")
    if args.smoke:
        require(set(jobs)==octets.SMOKE,"smoke cases")
    else:
        require(Counter(r["band"] for r in rows)==octets.BANDS,"bands")
        require([{k:str(v) for k,v in r.items()} for r in rows]==list(read(octets.ROOT/"cases.csv")),"input drift")
        output(ROOT/"cases.csv",rows,args.check)
    if args.plan:
        return
    dest = ROOT/"arm/counts.csv"
    if args.offline:
        table = read(dest)
        counts = {(r["case"],r["phase"],r["method"]):r for r in table}
        require(len(counts)==len(table),"duplicate trace")
    else:
        counts,_,_ = measure(jobs,methods=NAMES,replay=False,experiment="opening",roster=NAMES,layout=shape,
                             borrowed=BORROWED)
    verify(jobs,counts)
    if not args.smoke:
        output(dest,counts.values(),args.check)
    print("checked",len(counts)//2,"products per direction, identical dense scans and saved bytes")


if __name__=="__main__":
    main(options(__doc__,"opening",NAMES))
