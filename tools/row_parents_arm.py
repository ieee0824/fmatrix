"""Check exact first-occurrence witnesses and scalar ARM projections."""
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
from row_frontier_arm import ROOT as PRIOR
from row_states_arm import measure
import row_widekeys_arm as wide
from zeroprobe.build_probe import method_names

ROOT = PRIOR.parent/"parents"
NAMES = ("near","plain","prev","one","two")
SMOKE = ("corpus-uci-balance","corpus-uci-chess","corpus-mnist-3","corpus-mnist-6")


def verify_rows(rows):
    reference = {r["case"]:r for r in read(PRIOR/"go.csv") if r["method"]=="near"}
    index = {(r["case"],r["method"]):r for r in rows}
    require(len(index)==len(rows)==56,"parent census coverage")
    totals = defaultdict(Counter)
    for case,r in reference.items():
        values = [index[case,mode] for mode in NAMES[1:]]
        require(int(values[0]["skipped"])==int(values[0]["candidates"])==0 and
                values[2]["candidates"]==values[3]["candidates"],"parent candidates")
        for x in values:
            require(all(r[k]==x[k] for k in ("n","m","queries","raw_rows")),"changed traversal")
            d = {k:int(v) for k,v in x.items() if k not in ("case","method")}
            require(d["hashed"]+d["skipped"]==d["raw_rows"] and d["hashed"]>=d["queries"] and
                    min(d["candidates"],d["skipped"])>=0 and d["candidates"]<=(d["m"]-1)*(d["n"]+1),
                    "volume")
            totals[x["method"]].update(d)
    for name,z in totals.items():
        print(name,z,flush=True)


def audit(args, root, family, verify):
    if args.go:
        with TemporaryDirectory() as tmp:
            dest = Path(tmp)/"go.csv"
            subprocess.run(["go","test","./internal/coindex","-run","^Test"+("Parent" if family=="parents" else family.capitalize())+"Public$","-count=1"],
                           cwd=root.parents[2],env={**os.environ,"FMATRIX_"+family.upper()+"_AUDIT":str(dest)},check=True)
            rows = read(dest)
    else:
        rows = read(root/"go.csv")
    verify(rows)
    output(root/"go.csv",rows,args.check)


def jobs(smoke,names):
    plans = {r["case"]:r for r in read(wide.ROOT/"plans.csv") if r["mode"]=="ops" and r["cap"]=="16"}
    for r in read(corpus.ROOT/"cases.csv"):
        case = r["case"]
        if smoke and case not in SMOKE:
            continue
        work = {k:wide.schedule(r,k,plans[case]) for k in names}
        yield case,(None,r,work)


def run(args,family,root,names,verify):
    require(not args.offline or args.check,"--offline needs --check")
    require(not (args.offline and args.go),"--go uses raw panels")
    require(not (args.smoke and (args.check or args.go)),"--smoke uses the guest")
    require(tuple(method_names(family))==names,"method order")
    if not args.smoke:
        audit(args,root,family,verify)
    if args.plan:
        return
    tasks = dict(jobs(args.smoke,names))
    require(len(tasks)==(4 if args.smoke else 14),"case count")
    dest = root/"arm/counts.csv"
    if args.offline:
        rows = read(dest)
        counts = {(r["case"],r["phase"],r["method"]):r for r in rows}
        require(len(counts)==len(rows),"duplicate measurement")
    else:
        counts,_,_ = measure(tasks,methods=names,replay=False,experiment=family,roster=names,
                             layout=corpus.signed.shape)
    wide.verify(tasks,counts,names)
    for c in tasks:
        for field in ("insns","left_B","work_B","work_read_B","work_write_B"):
            require(len({int(counts[c,"full",k][field]) for k in names})==1,(c,field))
    if not args.smoke:
        output(dest.with_name("work.csv"),(p for _,_,s in tasks.values() for p in s.values()),args.check)
        output(dest,counts.values(),args.check)
    print("checked",len(counts)//2,"ARM products in each direction")


def options(description):
    cli = ArgumentParser(description=description)
    for opt in ("--check","--offline","--go","--smoke","--plan"):
        cli.add_argument(opt,action="store_true")
    return cli.parse_args()


if __name__=="__main__":
    run(options(__doc__),"parents",ROOT,NAMES,verify_rows)
