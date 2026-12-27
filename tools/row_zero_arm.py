"""Cross-check Zero table layouts and sparse scans with two raspi0 boot orders."""
from argparse import ArgumentParser
from armprobe.report import require
from row_compact import read
from row_order import output
from row_states_arm import measure
from zeroprobe.build_probe import method_names, ROOT

DATA = ROOT/"results/row-order"
SOURCES = {"layout":("paint","translate/priced/fence/routes"),"fast":("paint",)}
SMALL = ("tr-paint-sorted-257","tr-paint-full-257","tr-paint-plain-257","tr-front-4093x128")


def inputs_for(family,small):
    inputs = {}
    for source in SOURCES[family]:
        for r in read(DATA/source/"arm/counts.csv"):
            n = r["case"]
            if int(r["k"])!=128 or r["phase"]!="full" or (small and n not in SMALL):
                continue
            specs = inputs.setdefault(n,(None,dict(m=r["m"],k=r["k"],degree=0)))[1]
            specs[r["method"]] = (int(r["left_B"]),int(r["work_B"]))
    require(len(inputs)==({"layout":4,"fast":3} if small else {"layout":30,"fast":18})[family],"input set")
    return inputs


def shape(name,items):
    data = items[1]
    m = int(data["m"])
    key = name.removeprefix("arm-")
    if key in data:
        left,work = data[key]
    else:
        require(key.startswith(("p0","p32","p64","p128","xor-","sign-")),"unknown "+name)
        left = 16*m
        work = 34720 if key.startswith("p") else 32768
    return left,work,0,0,0


def verify(family,inputs,methods,counts):
    require(len(counts)==2*len(inputs)*len(methods),"unexpected samples")
    equality = ("insns","loads","stores","read_B","write_B","dst_write_B","work_read_B","work_write_B")
    for case,items in inputs.items():
        m = int(items[1]["m"])
        for name in methods:
            left,work = shape(name,items)[:2]
            for phase in ("setup","full"):
                r = counts[case,phase,name]
                for k,expected in (("m",m),("k",128),("left_B",left),("work_B",work),
                                   ("dst_read_B",0),("dst_write_B",16*m if phase=="full" else 0)):
                    require(int(r[k])==expected, f"{case} {phase} {name} {k}")
                alloc = int(r["allocated_B"])
                require(int(r["insns"])>0 and (alloc>=left if phase=="setup" else alloc==0),"arena")
            if family=="layout" and name not in methods[:4]:
                require((int(r["work_read_B"]),int(r["work_write_B"]))==
                        (16*255*8+16*m*8,16*256*8),f"layout traffic {case} {name}")
            if name.startswith("arm-"):
                other = counts[case,"full",name[4:]]
                for k in ("work_read_B","work_write_B"):
                    require(int(r[k])==int(other[k]),f"{name} {k}")
        if family=="layout":
            for variants in (methods[4:12],methods[12:17],methods[17:]):
                for k in equality:
                    found = [int(counts[case,"full",label][k]) for label in variants]
                    require(len(set(found))==1,f"not equal {case} {variants} {k} {found}")


def main(args):
    family = args.family
    methods = tuple(method_names(family))
    jobs = inputs_for(family,args.smoke)
    dest = DATA/family/"arm/counts.csv"
    if args.offline:
        require(not args.smoke and args.check, "use --offline with --check")
        rows = read(dest)
        counts = {(r["case"],r["phase"],r["method"]):r for r in rows}
        require(len(counts)==len(rows),"duplicate record")
    else:
        dest.parent.mkdir(parents=True,exist_ok=True)
        counts,_,_ = measure(jobs,methods=methods,replay=False,experiment=family,roster=methods,layout=shape)
    verify(family,jobs,methods,counts)
    if not args.smoke:
        output(dest,counts.values(),args.check)
    print(family,len(jobs),"inputs,",len(counts)//2,"cross-checked products per boot order")


if __name__=="__main__":
    ap = ArgumentParser(description=__doc__)
    ap.add_argument("family",choices=SOURCES)
    ap.add_argument("--smoke",action="store_true")
    ap.add_argument("--offline",action="store_true")
    ap.add_argument("--check",action="store_true")
    main(ap.parse_args())
