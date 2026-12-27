"""ARMv6 schedules with one base for two adjacent address windows."""
from argparse import ArgumentParser

from armprobe.report import require
from row_compact import read
from row_order import output
from row_states_arm import measure
import row_hop_arm as ref
from row_rotor_asm import OUTPUT,source
from zeroprobe.build_probe import method_names

ROOT = ref.ROOT.parent/"rotor"
NAMES = ("fast8","pair6","pair7","addr6","addr7","addr8",
         "pos6","pos7","pos8","rot6","rot7","rot8","bulk6","bulk7","bulk8",
         "ten6","ten7","ten8","tight6","tight7")


def shape(name,items):
    if name in ref.NAMES:
        return ref.shape(name,items)
    width = int(name[-1])
    m = int(items[1]["m"])
    stride = (24,20,16)
    if name.startswith("tight"):
        stride = (22,19)
    elif name.startswith("ten"):
        stride = (28,24,24)
    return m*stride[width-6],8*(1348,2308,4096)[width-6],0,0,0


def main(args):
    require(not args.offline or args.check,"--offline needs --check")
    require(not (args.smoke and args.check),"smoke uses guest")
    require(tuple(method_names("rotor"))==NAMES,"guest order")
    require(OUTPUT.read_text()==source(),"assembly schedule")
    jobs = {r["case"]:(None,r) for r in ref.records(args.offline,args.smoke)}
    require(len(jobs)==(3 if args.smoke else 27),"cases")
    previous = {r["case"]:r for r in read(ref.ROOT/"cases.csv")}
    for name,(_,r) in jobs.items():
        require(previous[name]=={k:str(v) for k,v in r.items()},"different input "+name)
    dest = ROOT/"arm/counts.csv"
    if args.offline:
        rows = read(dest)
        counts = {(r["case"],r["phase"],r["method"]):r for r in rows}
        require(len(rows)==len(counts),"duplicate counters")
    else:
        counts,_,_ = measure(jobs,methods=NAMES,replay=False,experiment="rotor",roster=NAMES,layout=shape)
    ref.verify(jobs,counts,NAMES,shape)
    if not args.smoke:
        output(dest,counts.values(),args.check)
    print("checked",len(counts)//2,"products per order")


if __name__=="__main__":
    cli = ArgumentParser(description=__doc__)
    for opt in ("--check","--offline","--smoke"):
        cli.add_argument(opt,action="store_true")
    main(cli.parse_args())
