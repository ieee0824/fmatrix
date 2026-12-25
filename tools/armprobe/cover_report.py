"""Check no-exception covers with independent PMM1 geometry and CPU counters."""
import argparse
import csv
from collections import Counter
from pathlib import Path
from statistics import median

if __package__:
    from . import chain_report as cr, cover_cases as cc
else:
    import chain_report as cr
    import cover_cases as cc

require, pr = cr.require, cr.pr
DEFAULT = pr.DEFAULT.parent/"chain-cover"
BASES = ("dense","csr","local-ops","local-two","local-chain","local-chain-bytes")
METRICS = ("retained_B","left_insns","fresh_insns","fills","read_B","write_B")


def group(suite, sample, base):
    result = dict(suite=suite, reference=base, cases=len(sample))
    for k in METRICS:
        pairs = [(r["local-cover"][k],r[base][k]) for r in sample]
        result[k+"_wins"] = sum(x<y for x,y in pairs)
        result[k+"_losses"] = sum(x>y for x,y in pairs)
        ratios = [1-x/y for x,y in pairs if y]
        result[k+"_median_saved_pct"] = (f"{100*median(ratios):.6f}"
                                          if len(ratios)==len(pairs) else "NA")
    return result


def render(stream,verify=False,zip_only=False,votes=False):
    totals = cc.VOTES if votes else cc.ZIP if zip_only else cc.TOTALS
    data = pr.read(stream,totals,cc.NAMES)
    require(Counter(s for s,_ in data)==totals,"wrong study sizes")
    known = {}
    for folder in ("chain-stream","chain-stream-known"):
        with (DEFAULT.parent/folder/"summary.csv").open() as f:
            for r in csv.DictReader(f):
                known[r["suite"],r["case"],r["method"]] = r
    summaries, grouped, residuals, seen = [], [], [], set()
    vote_reference = {}
    for suite in totals:
        if verify:
            _, tests = cc.series(suite)
            for meta,tables in tests:
                g = data[suite,meta["case"]]
                for name,table in tables.items():
                    require(all(g[name]["fresh"][k]==x for k,x in (meta|table).items()),
                            f"independent solver {meta['case']} {name}")
        sample = {}
        for s,key in sorted(data):
            if suite!=s:
                continue
            rows = pr.summarize(data[s,key],cc.NAMES)
            c = rows["local-cover"]
            require(c["inputs"] not in seen, "duplicate input")
            seen.add(c["inputs"])
            if s in cc.VOTES:
                count = key.split("-")
                require(len(count)==3 and count[0]=="vote" and count[1] in ("0032","0128","0512","1024")
                        and count[2] in (("12","09") if s=="vote-high" else ("06","04")),
                        "wrong vote study name")
                require((c["m"],c["k"],c["n"],c["nnz"])==(193,4096,4,193*int(count[1])),
                        "wrong vote shape")
                stats = tuple(c[t] for t in pr.GEOMETRY+["second","extra"])
                require(vote_reference.setdefault(count[1],stats)==stats,
                        "cell support changed with correlation")
            elif s!="coverwide" and s not in cc.ZIP:
                for name in cc.chains.NAMES:
                    old = known[s,key,name]
                    require(all(str(rows[name][k])==old[k] for k in
                                pr.META+pr.GEOMETRY+["mixed","second","extra"]), "control changed")
            if key.endswith("-shuffle"):
                paired = "chain" if s=="shuffle" else s
                twin = data[paired,key.removesuffix("-shuffle")]["local-cover"]["fresh"]
                require(all(c[k]==twin[k] for k in ("m","k","n","nnz","active","answer")),
                        "permutation changed the product")
                if s in cc.ZIP:
                    require(all(c[k]==twin[k] for k in pr.GEOMETRY+["second","extra"]),
                            "within-cell exchange changed a whole cover")
            for name in cc.chains.CHAIN:
                cr.contrast(rows,name,segmented=True)
            a = rows["local-chain"]
            require(c["retained_B"]>=rows["local-chain-bytes"]["retained_B"] and
                    c["work_B"]==a["work_B"] and cr.tr.predict(c)[0]>=cr.tr.predict(a)[0],
                    "relaxed feasible set got worse")
            delta = c["fresh_insns"]-a["fresh_insns"]
            model = cr.tr.predict(c)[0]-cr.tr.predict(a)[0]
            residuals.append(dict(suite=s,case=key,measured_delta=delta,stream_delta=model,
                                  wrapper_delta=delta-model,panels=(c["n"]+3)//4))
            label = s+("-shuffle" if key.endswith("-shuffle") and s!="shuffle" else "")
            sample.setdefault(label,[]).append(rows)
            summaries.extend(rows.values())
        for name,sub in sample.items():
            grouped.extend(group(name,sub,base) for base in BASES)
    return {name+".csv":pr.panel_cost.csv_report(rows) for name,rows in (
            ("summary",summaries),("groups",grouped),("residuals",residuals))}


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--dir",type=Path)
    study = p.add_mutually_exclusive_group()
    study.add_argument("--zip",action="store_true",help="check the 12 matched slot inputs")
    study.add_argument("--votes",action="store_true",help="check the 16 correlated pair inputs")
    p.add_argument("--verify-inputs",action="store_true")
    p.add_argument("--check",action="store_true")
    args = p.parse_args()
    if args.dir is None:
        args.dir = DEFAULT.parent/"chain-votes" if args.votes else DEFAULT.parent/"chain-slots" if args.zip else DEFAULT
    with (args.dir/"unified.csv").open() as f:
        files = render(f,args.verify_inputs,args.zip,args.votes)
    for name,text in files.items():
        if args.check:
            require((args.dir/name).read_text()==text,"stale "+name)
        else:
            (args.dir/name).write_text(text)


if __name__=="__main__":
    main()
