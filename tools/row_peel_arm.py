"""Independently intersect conditional row sets and check disjoint ARM products."""
from argparse import ArgumentParser
from functools import reduce
from operator import or_

from armprobe.report import require
from row_compact import read
from row_match import FIXTURES
from row_order import output
from row_states_arm import measure
import row_suffixes_arm as sf
from zeroprobe.build_probe import method_names

ROOT = sf.ROOT.parent/"peel"
NAMES = ("direct-or-csr","fast4","rot8","guard","live","long","prefix0","prefix16","peel0","peel16")
MODES = NAMES[-4:]
SMOKE = ("corpus-uci-tic","corpus-mnist-2","trap-prefix-0","suffixes-plane-1021")


def partition(words,name):
    """Operate on a Python set of distinct residuals; do not assign byte IDs."""
    start = 16 if name.endswith("16") else 0
    extend = name.startswith("peel")
    rows = set(words)
    cores,supports,sizes = [],[],[]
    while rows!={0}:
        active = reduce(or_,rows)
        order = sorted(sf.ref.bits(active),key=lambda j:(j-start)%128)
        core = 0
        for j in order:
            larger = core | 1<<j
            keys = set()
            for x in rows:
                keys.add(x&larger)
                if len(keys)>256:
                    break
            if len(keys)>256:
                break
            core = larger
        proto = {}
        for x in rows:
            key = x&core
            proto[key] = proto.get(key,x)&x if extend else key
        mask = reduce(or_,proto.values())
        require(all((x&proto[x&core])==proto[x&core] for x in rows),"overlap")
        rows = {x^proto[x&core] for x in rows}
        require(reduce(or_,rows)&core==0,"surviving core")
        cores.append(core)
        supports.append(mask)
        sizes.append(len(proto))
    return cores or [1],supports or [1],sizes or [1]


def schedule(r,name,cores,supports,sizes):
    widths = [x.bit_count() for x in supports]
    m = int(r["m"])
    require(1<=len(sizes)<=16 and len(cores)==len(sizes)==len(widths),"group count")
    seen = 0
    for i,(a,b,q) in enumerate(zip(cores,supports,sizes,strict=True)):
        require(0<a<=b<1<<128 and not a&~b and not seen&b,"support")
        require(1<=q<=min(256,m,1<<a.bit_count()),"key cardinality")
        if i+1<len(sizes):
            require(a.bit_count()>=8 and q>128,"prefix stops before overflow")
        seen |= a
    if name.startswith("prefix"):
        require(supports==cores,"prefix mask")
    fee = sum((12*((w+7)//8)+1)*q for w,q in zip(widths,sizes,strict=True))
    plan,work = sf.schedule(r,name,widths,sizes,fee)
    for label,seq in (("cores",cores),("supports",supports)):
        plan[label] = " ".join(f"{x:032x}" for x in seq)
    return plan,work


def prepare(r,name,words,saved):
    if words is None:
        rec = saved[r["case"],name]
        cores,supports = [[int(x,16) for x in rec[k].split()] for k in ("cores","supports")]
        sizes = list(map(int,rec["sizes"].split()))
    else:
        cores,supports,sizes = partition(words,name)
        require(reduce(or_,supports)==(reduce(or_,words) or 1),"lost column")
    return schedule(r,name,cores,supports,sizes)


def legacy(r,table,labels):
    return {name:{k:int(x) if k not in ("case","method") else x
                  for k,x in table[r["case"],name].items()} for name in labels}


def run(root,experiment,labels,jobs,plans,args):
    if not args.smoke:
        output(root/"cases.csv",(v[1] for v in jobs.values()),args.check)
        output(root/"plans.csv",plans,args.check)
        output(root/"arm/work.csv",(p for _,_,w in jobs.values() for p in w.values()),args.check)
    print("checked",len(plans),"plans",flush=True)
    if args.plan:
        return
    dest = root/"arm/counts.csv"
    if args.offline:
        raw = read(dest)
        counts = {(r["case"],r["phase"],r["method"]):r for r in raw}
        require(len(raw)==len(counts),"duplicate interval")
    else:
        counts,_,_ = measure(jobs,methods=labels,replay=False,experiment=experiment,roster=labels,
                             layout=sf.corpus.signed.shape)
    sf.wide.verify(jobs,counts,labels)
    if not args.smoke:
        output(dest,counts.values(),args.check)
    print("checked",len(counts)//2,"ARM products per direction")


def options(description,family,labels):
    cli = ArgumentParser(description=description)
    for opt in ("--check","--smoke","--offline","--plan","--saved"):
        cli.add_argument(opt,action="store_true")
    args = cli.parse_args()
    require(not args.offline or args.check,"--offline needs --check")
    require(not args.smoke or not (args.check or args.plan or args.saved),"smoke runs the guest")
    require(not args.saved or not (args.offline or args.plan),"--saved uses local fixtures")
    require(tuple(method_names(family))==labels,"guest dispatch")
    return args


def main(args):
    old = {(r["case"],r["method"]):r for r in read(sf.ROOT/"arm/work.csv")}
    saved = {(r["case"],r["method"]):r for r in read(ROOT/"plans.csv")} if args.offline or args.saved else {}
    jobs,plans = {},[]
    for r in read(sf.ROOT/"cases.csv"):
        c = r["case"]
        if args.smoke and c not in SMOKE:
            continue
        words = None if args.offline else sf.raw_words(r,(FIXTURES/(c+".pmm1")).read_bytes())
        work = legacy(r,old,NAMES[3:6])
        for label in MODES:
            p,work[label] = prepare(r,label,None if args.saved else words,saved)
            plans.append(p)
        require(work["prefix0"]["groups"]==work["long"]["groups"]==work["live"]["groups"],
                "minimal interval count")
        jobs[c] = None,r,work
    require(len(jobs)==(len(SMOKE) if args.smoke else 30),"case count")
    run(ROOT,"peel",NAMES,jobs,plans,args)


if __name__=="__main__":
    main(options(__doc__,"peel",NAMES))
