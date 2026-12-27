"""Verify equal-length flags, implicit ordering, byte cursors and checked Go codecs."""
from argparse import ArgumentParser

from armprobe.report import require
from row_compact import read
from row_match import FIXTURES
from row_order import output
from row_states_arm import measure
import row_rows23_arm as ref
from zeroprobe.build_probe import method_names

ROOT = ref.DATA/"streams23"
NAMES = ref.NAMES+("rowlen","branch","swap","inline4","byte4","go-raw","go-orbit","go-fold4","go-fold8")
LENGTH = {4:(7,8,9,9,10),8:(14,15,16,16,17,18,18,19,19)}


def records(alphabet,offline):
    name = "alphabet.csv" if alphabet else "cases.csv"
    if offline:
        originals = read(ref.ROOT/name)
        extra = read(ROOT/name)
        require(len(extra)==len(originals),"case count")
        for a,b in zip(originals,extra,strict=True):
            require(all(b[k]==v for k,v in a.items()),"reference cases")
            yield b
        return
    for r in (ref.alphabet if alphabet else ref.cases)(True):
        m = int(r["m"])
        data = (FIXTURES/(r["case"]+".pmm1")).read_bytes()[64:64+128*m]
        octets = [(sum(data[128*i:128*(i+8)])-16) for i in range(0,m-7,8)]
        require(len(octets)==m//8 and all(0<=t<=8 for t in octets),"octet layout")
        yield dict(r,**{"u"+str(t):octets.count(t) for t in range(9)})


def shape(name,items):
    if name in NAMES[8:13]:
        return ref.shape("split4",items)
    if name in ("go-raw","go-orbit"):
        return ref.shape("raw24" if name=="go-raw" else "orbit19",items)
    if name in ("go-fold4","go-fold8"):
        size = int(name[-1])
        r = items[1]
        key = "t" if size==4 else "u"
        groups = [int(r[key+str(t)]) for t in range(size+1)]
        m = int(r["m"])
        require(sum(groups)==m//size and all(v>=0 for v in groups),"block count")
        return sum(a*b for a,b in zip(groups,LENGTH[size],strict=True))+3*(m%size),0,0,0,0
    return ref.shape(name,items)


def main(args):
    require(not args.offline or args.check,"--offline requires --check")
    require(not args.smoke or not (args.check or args.alphabet),"smoke uses the normal guest")
    require(tuple(method_names("streams23"))==NAMES,"name order")
    jobs = {r["case"]:(None,r) for r in records(args.alphabet,args.offline)}
    require(len(jobs)==(22 if args.alphabet else 42),"coverage")
    if args.smoke:
        jobs = {k:jobs[k] for k in ("tr-paint-plain-257","rows23-all2-509","rows23-all3-509",
                                    "rows23-front64-509","rows23-spread2-509")}
    path = ROOT/"arm"/("alphabet.csv" if args.alphabet else "counts.csv")
    names = NAMES[8:] if args.alphabet else NAMES
    if args.offline:
        rows = read(path)
        counts = {(r["case"],r["phase"],r["method"]):r for r in rows}
        require(len(counts)==len(rows),"duplicate counters")
    else:
        counts,_,_ = measure(jobs,methods=names,replay=False,experiment="streams23",roster=NAMES,layout=shape)
    ref.verify(jobs,names,counts,shape)
    if not args.smoke:
        output(ROOT/("alphabet.csv" if args.alphabet else "cases.csv"),(v[1] for v in jobs.values()),args.check)
        output(path,counts.values(),args.check)
    print(len(jobs),"inputs,",len(counts)//2,"verified products per boot order")


if __name__=="__main__":
    parser = ArgumentParser(description=__doc__)
    for flag in ("--smoke","--offline","--check","--alphabet"):
        parser.add_argument(flag,action="store_true")
    main(parser.parse_args())
