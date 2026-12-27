"""Measure the frequent-mask plans, including both input and output traffic for corrections."""
from armprobe.report import require
from row_compact import read
from row_order import output
import row_hot_plan as ref
import row_peel_arm as peel
from row_states_arm import measure
import row_suffixes_arm as sf
import row_votes_arm as votes


ROOT = ref.ROOT
NAMES = ("direct-or-csr","fast4","rot8","live","price","both4","once","four","proof")
SMOKE = {"corpus-uci-connect","corpus-mnist-0","corpus-mnist-2",
         "votes-before-8-12289","hot-interior-1-1021","hot-interior-8-12289"}


def detail(r,p):
    parts = ref.fields(p)
    widths = [x["end"]-x["start"] for x in parts]
    sizes = [x["q"] for x in parts]
    add = sum(x["positive"] for x in parts)
    sub = sum(x["negative"] for x in parts)
    fee = int(p["fee"])-6*int(r["m"])*len(widths)-24*(add+sub)
    _,work = sf.schedule(r,p["method"],widths,sizes,fee)
    work["left_B"] += 4*(add+sub+bool(add+sub))
    return dict(work,positive=add,negative=sub)


def plain(x):
    return {k:v if k in ("case","method") else int(v) for k,v in x.items()}


def controls(r,previous,saved):
    c,m = r["case"],int(r["m"])
    if r["band"]!="interior":
        return [plain(previous[c,method]) for method in ("live","both4")]
    if saved:
        return [plain(saved[c,method]) for method in ("live","both4")]
    cols = votes.sets(r)
    records,qrows = votes.oracle(cols,m)
    live = dict(sf.schedule(r,"live",*sf.solve(qrows,1))[1],positive=0,negative=0)
    both = votes.solve(c,"both4",votes.best_edges(records,m,"both4"),m,len(cols))
    return live,votes.details(both)


def main(args):
    rows = read(ROOT/"cases.csv")
    plans = {(p["case"],p["method"]):p for p in read(ROOT/"plans.csv")}
    previous = {(p["case"],p["method"]):p for p in read(votes.ROOT/"arm/work.csv")}
    saved = ({(p["case"],p["method"]):p for p in read(ROOT/"arm/work.csv")}
             if args.offline or args.saved else {})
    jobs = {}
    for r in rows:
        c = r["case"]
        if args.smoke and c not in SMOKE:
            continue
        if not args.offline:
            ref.contents(r)
        chosen = {mode:plans[c,mode] for mode in ref.MODES}
        ref.check(r,chosen)
        live,both = controls(r,previous,saved)
        work = {method:detail(r,a) for method,a in chosen.items()}
        work.update(live=live,both4=both)
        if (c,"price") in previous:
            require(plain(previous[c,"price"])==work["price"],"old price")
        jobs[c] = None,r,{mode:work[mode] for mode in NAMES[3:]}
    if args.smoke:
        require(set(jobs)==SMOKE,"smoke cases")
    else:
        require(len(jobs)==26 and len(plans)==104,"coverage")
        output(ROOT/"arm/work.csv",(x for _,_,w in jobs.values() for x in w.values()),args.check)
    if args.plan:
        return
    dest = ROOT/"arm/counts.csv"
    if args.offline:
        table = read(dest)
        counts = {(r["case"],r["phase"],r["method"]):r for r in table}
        require(len(counts)==len(table),"duplicate trace")
    else:
        counts,_,_ = measure(jobs,methods=NAMES,replay=False,experiment="hot",roster=NAMES,
                             layout=sf.corpus.signed.shape)
    votes.verify(jobs,counts,NAMES)
    if not args.smoke:
        output(dest,counts.values(),args.check)
    print("checked",len(counts)//2,"ARM products per direction")


if __name__=="__main__":
    main(peel.options(__doc__,"hot",NAMES))
