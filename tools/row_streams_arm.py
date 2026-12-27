"""Verify signed stream conversions and per-row patches on the ARM1176 guest."""
from argparse import ArgumentParser

from armprobe.report import require
import row_streams as family
import row_compact
from row_order import output
from row_states_arm import measure

ROOT = family.ROOT/"arm"
METHODS = family.NAMES


def take(r):
    if r["suite"]=="designed":
        return r["base"] in ("grid-9","grid-32")
    return r["source"] in ("nursery","car","mushroom","connect") and r["suite"] in ("full","prime")


def shape(method,items):
    p=items[1]
    left,work=family.costs(p)[method]
    encoded,size=0,0
    if method in METHODS[3:]:
        key=method if method in METHODS[3:6] else "dual-i"
        encoded=int(p[key+"_encoded"])
        if encoded:
            q,m=int(p[key+"_span"]),int(p["m"])
            size=q+(m+q-1)//q
    return left,2*work if method=="dense" else work,encoded,size,0


def verify(jobs,counts):
    require(len(counts)==2*len(METHODS)*len(jobs),"streams counters")
    for key,items in jobs.items():
        p=items[1]
        m,k=int(p["m"]),int(p["k"])
        for method in METHODS:
            left,work,is_table,entries,_=shape(method,items)
            for phase in ("setup","full"):
                r=counts[key,phase,method]
                for attr,expected in (("m",m),("k",k),("left_B",left),("work_B",work)):
                    require(int(r[attr])==expected,f"{key} {method} {attr}: {r[attr]} != {expected}")
                size=int(r["allocated_B"])
                require(int(r["insns"])>0 and (size>=left if phase=="setup" else size==0),"allocation")
            if method in METHODS[:3]:
                continue
            name=method if method in METHODS[3:6] else "dual-i"
            edits=p["patch_rows"] if method.endswith(("-words","-rows")) else int(p[name+"_corrected"])
            label=key+" "+method
            if not is_table or work:
                require(int(r["dst_write_B"])==16*(m+edits) and int(r["dst_read_B"])==16*edits,
                        label+" full-width corrections")
                if is_table:
                    require(int(r["work_write_B"])==8*entries,label+" external writes")
                continue
            require(int(r["work_write_B"])==int(r["work_read_B"])==0,label+" no external tables")
            require(int(r["dst_write_B"])>=16*(m+edits)+8*entries and
                    int(r["dst_read_B"])>=8*m+16*edits,label+" aliased traffic")
            if method!="left-any":
                require(int(r["dst_write_B"])==16*(m+edits)+8*entries,label+" alias writes")


def main():
    parser=ArgumentParser(description=__doc__)
    parser.add_argument("--offline",action="store_true")
    parser.add_argument("--check",action="store_true")
    parser.add_argument("--smoke",action="store_true")
    args=parser.parse_args()
    require(not(args.smoke and (args.offline or args.check)),"smoke checks use QEMU only")
    path=ROOT/"counts.csv"
    jobs={key:(None,r) for key,r in family.archive(not args.offline).items() if take(r)}
    require(len(jobs)==18,"streams guest roster")
    if args.smoke:
        jobs={k:v for k,v in jobs.items() if k in ("dual-xor-9","dual-union-9","dual-paired-9")}
        require(len(jobs)==3,"smoke roster")
    if args.offline:
        saved=row_compact.read(path)
        counts={(r["case"],r["phase"],r["method"]):r for r in saved}
        require(len(counts)==len(saved),"duplicate record")
    else:
        counts,_,_=measure(jobs,methods=METHODS,replay=False,experiment="streams",roster=METHODS,layout=shape)
    verify(jobs,counts)
    if not args.smoke:
        output(path,counts.values(),args.check)
    print("verified",len(jobs),"inputs,",len(counts)//2,"products per boot order")


if __name__=="__main__":
    main()
