"""Compare extraction with identical compressed plans on two raspi0 boot orders."""
from argparse import ArgumentParser
from row_order import output
from row_compact import read
from row_states_arm import measure
from row_match import FIXTURES
from armprobe.report import require
from zeroprobe.build_probe import method_names
import row_rows23_arm as ref
import row_switch23_arm as sw

ROOT = ref.DATA/"stage23"
NAMES = ("one","dp128","chunk-one","chunk-dp","word-one","word-dp","reg-one","reg-dp","pred24","reg-pred")


def rawfnv(rows):
    digest = 2166136261
    for row in rows:
        for x in (*row,0) if len(row)==2 else row:
            digest = ((digest^x)*16777619)&0xffffffff
    return digest


def records(alphabet,offline):
    if offline:
        plans = {r["case"]:r for r in read(ROOT/("alphabet.csv" if alphabet else "cases.csv"))}
        require(len(plans)==(22 if alphabet else 60),"panel count")
        if not alphabet:
            for p,r in sw.records(False):
                x = plans[r["case"]]
                require(all(str(v)==x[k] for k,v in r.items()),"source mismatch")
                for name in ("one","dp128"):
                    require(all(int(p[name][k])==int(x[name+"_"+k]) for k in ("left_B","fnv","runs","body")),"same plan")
        else:
            for r in read(ref.ROOT/"alphabet.csv"):
                require(all(plans[r["case"]][k]==v for k,v in r.items()),"alphabet metadata")
        yield from plans.values()
        return
    panels = ((None,r) for r in ref.alphabet(True)) if alphabet else sw.records(True)
    for plans,r in panels:
        key,m = r["case"],int(r["m"])
        data = (FIXTURES/(key+".pmm1")).read_bytes()[64:64+128*m]
        rows = [tuple(i for i,b in enumerate(data[j:j+128]) if b) for j in range(0,len(data),128)]
        require(len(rows)==m and all(len(x) in (2,3) for x in rows),"degree")
        flags = [int(any(len(x)==3 for x in rows[i:i+4])) for i in range(0,m-3,4)]
        x = dict(r,pred_fnv=rawfnv(rows))
        for name in ("one","dp128"):
            p = sw.plan(key,rows,flags,name)
            if plans is not None:
                require(p==plans[name],"literal order")
            x.update({name+"_"+k:p[k] for k in ("left_B","fnv","runs","body")})
        yield x


def shape(name,items):
    r = items[1]
    i = NAMES.index(name)
    if i>=8:
        return 3*int(r["m"]),0,int(r["pred_fnv"]),0,0
    mode = NAMES[i%2]
    size,h,runs,body = (int(r[mode+"_"+k]) for k in ("left_B","fnv","runs","body"))
    return size,0,h,runs,body


def main(args):
    require(not args.offline or args.check,"offline only with --check")
    require(not args.smoke or not (args.check or args.alphabet),"smoke modes")
    require(tuple(method_names("stage23"))==NAMES,"order")
    jobs = {r["case"]:(None,r) for r in records(args.alphabet,args.offline)}
    require(len(jobs)==(22 if args.alphabet else 60),"panels")
    if args.smoke:
        jobs = {k:v for k,v in jobs.items() if k.endswith("-1021") and
                v[1]["profile"] in ("all2","all3","front8","spread9","patch6","spread14")}
    names = ("word-dp","reg-dp","reg-pred") if args.alphabet else NAMES
    path = ROOT/"arm"/("alphabet.csv" if args.alphabet else "counts.csv")
    if args.offline:
        rows = read(path)
        counts = {(r["case"],r["phase"],r["method"]):r for r in rows}
        require(len(rows)==len(counts),"duplicates")
    else:
        counts,_,_ = measure(jobs,methods=names,replay=False,experiment="stage23",roster=NAMES,layout=shape)
    ref.verify(jobs,names,counts,shape)
    for case in jobs:
        for label in names:
            i = NAMES.index(label)
            base = (NAMES[i%2] if i<8 else "pred24") if not args.alphabet else ("word-dp" if i<8 else "reg-pred")
            for metric in ("insns","read_B","write_B"):
                require(counts[case,"full",base][metric]==counts[case,"full",label][metric],"different product "+metric)
    if not args.smoke:
        output(ROOT/("alphabet.csv" if args.alphabet else "cases.csv"),(r for _,r in jobs.values()),args.check)
        output(path,counts.values(),args.check)
    print(len(jobs),"inputs,",len(counts)//2,"products and plans per order")


if __name__=="__main__":
    parser = ArgumentParser(description=__doc__)
    for flag in ("--smoke","--alphabet","--offline","--check"):
        parser.add_argument(flag,action="store_true")
    main(parser.parse_args())
