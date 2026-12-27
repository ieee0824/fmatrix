"""Revisit the 51 fixed-byte partitions using immutable tags, without changing the timed plans."""
from argparse import ArgumentParser
from collections import Counter,defaultdict
from functools import reduce
from hashlib import sha256
from operator import and_

from armprobe.report import require
from row_anchor_arm import ROOT, sf, read, FIXTURES
from row_order import output
from row_tag_projection import solve


def classify(r,saved):
    words = sf.raw_words(r,(FIXTURES/(r["case"]+".pmm1")).read_bytes())
    groups = defaultdict(set)
    for x in words:
        groups[x&255].add(x)
    prefix = sorted(groups)
    rows = [groups[i] for i in prefix]
    projection = solve(rows,prefix)
    fixed = {x^p for cl,p in zip(rows,prefix,strict=True) if reduce(and_,cl)==p for x in cl}
    lower = max(projection.lower + int(projection.count==0),len(fixed))
    upper = int(saved["tail"])
    first = ""
    if projection.status=="exact":
        upper = len(projection.dictionary)
        first = sha256(b"".join(x.to_bytes(16,"little") for x in projection.prototypes)).hexdigest()
        require(lower==upper and upper<=int(saved["tail"]),"attained optimum")
    require(lower<=upper,"invalid interval")
    return dict(case=r["case"],m=int(r["m"]),previous=saved["status"],before=int(saved["tail"]),
                tags=projection.tags,peak=projection.peak,blocks=projection.blocks,
                projected=projection.lower,stationary=len(fixed),status=projection.status,
                at_bound="" if projection.count is None else projection.count,lower=lower,upper=upper,
                decision="fits" if upper<=256 else ("impossible" if lower>256 else "unknown"),
                first=first)


def verify(rows,plans):
    require(len(rows)==len(plans)==51,"incomplete survey")
    require([r["case"] for r in rows]==list(plans),"case order")
    stats = Counter()
    for r in rows:
        p = plans[r["case"]]
        upper,lower,before,projected,fixed = (int(r[k]) for k in ("upper","lower","before","projected","stationary"))
        require((r["previous"],before)==(p["status"],int(p["tail"])),"different timed control")
        status = r["status"]
        require(status in ("shape","equations","exact","ambiguous"),"bad status")
        require(lower==max(projected+int(status in ("shape","equations")),fixed),"lower certificate")
        require(int(p["most"])<=projected<=lower<=upper<=before,"bounds")
        if status=="exact":
            require(lower==upper and int(r["at_bound"])>0 and len(r["first"])==64,"missing solution")
        else:
            require(upper==before and not r["first"],"unverified improvement")
            require(str(r["at_bound"])==("" if status=="ambiguous" else "0"),"bad count")
        require((upper<=256 and r["decision"]=="fits") or
                (lower>256 and r["decision"]=="impossible"),"undecided")
        require((r["previous"]!="impossible" or lower>256) and
                (r["previous"] not in ("saturated","majority") or upper<=256),"earlier decision")
        stats[r["decision"]] += 1
        stats["tight"] += int(lower==upper)
        stats["new"] += int(upper<=256<before)
        stats["declined"] += int(r["previous"]=="unknown")
    print("projection",dict(stats))


def main():
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--offline",action="store_true")
    cli.add_argument("--check",action="store_true")
    args = cli.parse_args()
    require(not args.offline or args.check,"offline checks only")
    plans = {r["case"]:r for r in read(ROOT/"plans.csv") if r["method"]=="dense"}
    dest = ROOT/"projection.csv"
    rows = read(dest) if args.offline else [classify(r,plans[r["case"]]) for r in read(ROOT/"cases.csv")]
    verify(rows,plans)
    output(dest,rows,args.check)


if __name__=="__main__":
    main()
