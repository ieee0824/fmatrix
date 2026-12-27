"""Probe fixed 4-output arithmetic and check predicted full A32 instruction totals."""
from armprobe.report import require
from row_compact import read
from row_order import output
from row_states_arm import measure
import row_a32_plan as ref
import row_peel_arm as peel
import row_suffixes_arm as sf
import row_votes_arm as votes

ROOT = ref.ROOT
NAMES = ("direct-or-csr",) + ref.OLD + ref.MODES
SMOKE = {"corpus-uci-tic","corpus-uci-connect","corpus-mnist-2","a32-columns-3",
         "a32-coverage-104","a32-coverage-112","a32-coverage-120"}


def detail(r,plan):
    parts = ref.hot.fields(plan)
    widths = [x["end"]-x["start"] for x in parts]
    sizes = [x["q"] for x in parts]
    add = sum(x["positive"] for x in parts)
    sub = sum(x["negative"] for x in parts)
    masks = sum((12*((w+7)//8)+1)*q for w,q in zip(widths,sizes,strict=True))
    _,work = sf.schedule(r,plan["method"],widths,sizes,masks)
    work["left_B"] += 4*(add+sub+bool(add+sub))
    return dict(work,positive=add,negative=sub)


def main(args):
    rows = read(ROOT/"cases.csv")
    plans = {(p["case"],p["method"]):p for p in read(ROOT/"plans.csv")}
    require(len(rows)==36 and len(plans)==288,"coverage")
    jobs = {}
    for r in rows:
        c = r["case"]
        if args.smoke and c not in SMOKE:
            continue
        if not args.offline:
            ref.hot.contents(r)
        chosen = {mode:plans[c,mode] for mode in NAMES[1:]}
        ref.check(r,chosen)
        jobs[c] = None,r,{key:detail(r,p) for key,p in chosen.items()}
    if args.smoke:
        require(set(jobs)==SMOKE,"smoke cases")
    else:
        output(ROOT/"arm/work.csv",(x for _,_,w in jobs.values() for x in w.values()),args.check)
    if args.plan:
        return
    dest = ROOT/"arm/counts.csv"
    if args.offline:
        table = read(dest)
        counts = {(r["case"],r["phase"],r["method"]):r for r in table}
        require(len(counts)==len(table),"duplicate trace")
    else:
        counts,_,_ = measure(jobs,methods=NAMES,replay=False,experiment="a32",roster=NAMES,
                             layout=sf.corpus.signed.shape)
    votes.verify(jobs,counts,NAMES)
    first = rows[0]
    key = first["case"]
    constant = int(counts[key,"full","clean"]["insns"])-ref.actual(first,plans[key,"clean"])
    print("wrapper",constant,"from",key,"clean")
    for c,(_,r,_) in jobs.items():
        for method in NAMES[1:]:
            predicted = constant+ref.actual(r,plans[c,method])
            actual = int(counts[c,"full",method]["insns"])
            require(actual==predicted,f"{c} {method} predicted {predicted}, recorded {actual}")
    if not args.smoke:
        output(dest,counts.values(),args.check)
    print("checked",len(counts)//2,"products per direction,",8*len(jobs)-1,"further predictions")


if __name__ == "__main__":
    main(peel.options(__doc__,"a32",NAMES))
