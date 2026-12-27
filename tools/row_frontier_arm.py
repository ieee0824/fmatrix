"""Actual input rescans vs the exact positive and negative border simulation."""
from argparse import ArgumentParser
from collections import Counter,defaultdict
from pathlib import Path
import os
import subprocess
from tempfile import TemporaryDirectory

from armprobe.report import require
from row_compact import read
import row_corpus128_arm as corpus
from row_order import output
import row_pairtrap_arm as greedy
import row_projection_frontier as sim
from row_states_arm import measure
import row_widekeys_arm as wide
from zeroprobe.build_probe import method_names

ROOT = wide.ROOT.parent/"frontier"
NAMES = ("active3","gain","wide","near","batch")
SMOKE = ("corpus-uci-balance","corpus-uci-chess","corpus-mnist-3","corpus-mnist-6")


def verify_rows(rows):
    q = defaultdict(dict)
    for v in read(wide.ROOT/"keys.csv"):
        q[v["case"]][int(v["mask"])] = int(v["q"])
    index = {(r["case"],r["method"]):r for r in rows}
    require(len(index)==len(rows)==28,"row census coverage")
    totals = defaultdict(Counter)
    for case,m,n,small in sim.panels():
        q[case][0] = 1
        base = None
        for tag in ("near","batch"):
            r = index[case,tag]
            data = {k:int(v) for k,v in r.items() if k not in ("case","method")}
            model = sim.simulate(n,small,tag=="batch",q[case])
            require(data["n"]==n and data["m"]==m and data["single_rows"]==n*m and
                    data["pair_rows"]<=m*n*(n-1)//2,"initial scan")
            if base is None:
                base = data["pair_rows"]
            require(data["pair_rows"]==base,"different initial scan")
            for actual,pred in (("passes","passes"),("queries","queries"),("accepted","passed"),
                                ("derived","derived"),("reprojected","short_rows")):
                require(data[actual]==model[pred],(case,tag,actual,data[actual],model[pred]))
            require(data["raw_rows"]<=m*model["passes"] and data["extension_checks"]<=m*model["queries"],
                    "bound exceeded")
            if tag=="near":
                require(data["raw_rows"]>=model["passed"]*m and not data["extension_checks"],"direct volume")
            totals[tag].update(data)
    for k,v in totals.items():
        print(k,v,flush=True)


def audit(args):
    if args.go:
        with TemporaryDirectory() as tmp:
            dest = Path(tmp)/"go.csv"
            subprocess.run(["go","test","./internal/coindex","-run","^TestFrontierPublic$","-count=1"],
                           cwd=ROOT.parents[2],env=dict(os.environ,FMATRIX_FRONTIER_AUDIT=str(dest)),check=True)
            rows = read(dest)
    else:
        rows = read(ROOT/"go.csv")
    verify_rows(rows)
    output(ROOT/"go.csv",rows,args.check)


def jobs(smoke):
    plans = {(r["case"],r["method"]):r for r in read(greedy.ROOT/"plans.csv")}
    for r in read(corpus.ROOT/"cases.csv"):
        case = r["case"]
        if smoke and case not in SMOKE:
            continue
        work = {k:wide.schedule(r,k,plans[case,k if k in NAMES[:2] else "wide"]) for k in NAMES}
        yield case,(None,r,work)


def main(args):
    require(not args.offline or args.check,"--offline needs --check")
    require(not (args.offline and args.go),"--go uses raw panels")
    require(not (args.smoke and (args.check or args.go)),"--smoke uses the guest")
    require(tuple(method_names("frontier"))==NAMES,"method order")
    if not args.smoke:
        audit(args)
    if args.plan:
        return
    tasks = dict(jobs(args.smoke))
    require(len(tasks)==(4 if args.smoke else 14),"case count")
    dest = ROOT/"arm/counts.csv"
    if args.offline:
        rows = read(dest)
        counts = {(r["case"],r["phase"],r["method"]):r for r in rows}
        require(len(counts)==len(rows),"duplicate measurement")
    else:
        counts,_,_ = measure(tasks,methods=NAMES,replay=False,experiment="frontier",roster=NAMES,
                             layout=corpus.signed.shape)
    wide.verify(tasks,counts,NAMES)
    for c in tasks:
        for field in ("insns","left_B","work_B","work_read_B","work_write_B"):
            require(len({int(counts[c,"full",k][field]) for k in NAMES[2:]})==1,(c,field))
    if not args.smoke:
        output(dest.with_name("work.csv"),(p for _,_,s in tasks.values() for p in s.values()),args.check)
        output(dest,counts.values(),args.check)
    print("checked",len(counts)//2,"ARM products in each direction")


if __name__=="__main__":
    cli = ArgumentParser(description=__doc__)
    for opt in ("--check","--offline","--go","--smoke","--plan"):
        cli.add_argument(opt,action="store_true")
    main(cli.parse_args())
