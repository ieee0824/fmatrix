"""Separate the one-cell copy from both earlier ARMv6 baselines."""
import argparse
from collections import defaultdict
from pathlib import Path
from statistics import median

if __package__:
    from . import pairs_delta as p
else:
    import pairs_delta as p

DEFAULT = p.DEFAULT.parent/"chain-pairs-one"


def render(root,target='one'):
    results = []
    for tiny,names in ((False,("direct","aligned",target)),(True,("tiny","tiny-aligned","tiny-"+target))):
        before,previous,after = (p.load(root/("chain-pairs-"+s),tiny) for s in names)
        p.equal(before,after)
        p.equal(previous,after)
        for key,r in sorted(after.items()):
            s,case,t = key
            x,y = before[key],previous[key]
            p.require(r["arena_B"]==y["arena_B"] and r["left_insns"]==y["left_insns"],
                      "changed preparation")
            if s not in ("tiny","ragged"):
                continue
            n,k = r["n"],r["k"]
            label = ("panel" if n!=4 else "long" if s=="ragged" else
                     "none" if k<4 else "one" if k<8 else "several")
            results.append(dict(bucket=label,case=case,method=t,k=k,n=n,shift=r["b_skew"],
                                scalar=x["fresh_insns"],copy=y["fresh_insns"],current=r["fresh_insns"]))
    groups = defaultdict(list)
    for r in results:
        groups[r["bucket"],r["method"],int(bool(r["shift"]))].append(r)
    rows = []
    for (bucket,method,shifted),group in sorted(groups.items()):
        row = dict(bucket=bucket,method=method,shifted=shifted,cases=len(group))
        for ref in ("scalar","copy"):
            ratio = [x["current"]/x[ref] for x in group]
            row[ref+"_wins"] = sum(v<1 for v in ratio)
            row[ref+"_losses"] = sum(v>1 for v in ratio)
            for name,fn in (("min",min),("median",median),("max",max)):
                row[f"{ref}_{name}"] = f"{fn(ratio):.8f}"
        rows.append(row)
    return {"copy.csv":p.pr.pr.panel_cost.csv_report(results),"copy_groups.csv":p.pr.pr.panel_cost.csv_report(rows)}


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--dir",type=Path)
    ap.add_argument("--target",choices=("one","single"),default="one")
    ap.add_argument("--check",action="store_true")
    args = ap.parse_args()
    if args.dir is None:
        args.dir = DEFAULT.parent/("chain-pairs-"+args.target)
    for name,text in render(args.dir.parent,args.target).items():
        if args.check:
            p.require((args.dir/name).read_text()==text,"stale "+name)
        else:
            (args.dir/name).write_text(text)


if __name__=="__main__":
    main()
