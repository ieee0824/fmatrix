"""Measure scan alone and end-to-end packing on identical ternary inputs."""
import argparse
import csv
import gzip
from collections import defaultdict
from datetime import datetime
from statistics import median

from single import collect, probes
from tern_groups import summarize
from tern_load import compare, combine
from tern_product import CLOCKS, ROOT, elapsed, flag, require, routing_profile, save

METHODS = ("pack","packscalar","packscan","packnibble","scalar","scan","nibble","copynibble")
CONTRASTS = ("scan/scalar nibble/scalar nibble/scan copynibble/nibble "
             "packnibble/packscan packnibble/packscalar packscan/packscalar "
             "packnibble/pack packscan/pack packscalar/pack").split()
DEST = ROOT/"classify"
PAIRS = 12


def profile():
    return {case:(ix//2,row) for case,(ix,row) in routing_profile().items() if row["n"]=="1"}


def audit(rows,series,pairs=PAIRS):
    groups=collect(rows)
    book=profile()
    require(len(book)==len(groups)==132 and {k[0] for k in groups}==set(book),"cases")
    ordered=sorted(x for r in rows for x in probes(r))
    ref=ordered[len(ordered)//5]
    stamps=[]
    for r in rows:
        ix,p=book[r["case"]]
        stamps.append(datetime.fromisoformat(r["start"].replace("Z","+00:00")))
        require(r["phase"]=="pack" and int(r["series"])==series and int(r["per_rep"])==1 and
                int(r["order_seed"])==971*series+ix and all(r[k]==p[k] for k in
                ("m","k","n","band","seed","sha256")),"wrong input")
        require(r["left_B"]==p["payload_B" if r["method"]=="pack" else "linear_B"] and
                int(r["work_B"])==0,"storage")
        require(all(int(r[k])>0 for k in CLOCKS),"invalid clock")
        r["flags"]=flag(r,ref)
        r["flag"]=any(r["flags"])
    require(all(a<b for a,b in zip(stamps,stamps[1:])),"clock order")
    require(all(len(g)==2*pairs and set(g[0,0])==set(METHODS) for g in groups.values()),"schedule")
    for g in groups.values():
        require(all(len({batch[m]["probe_reps"] for batch in g.values()})==1 for m in METHODS),
                "control repetitions changed")
    return groups,dict(series=series,first=stamps[0].isoformat(),last=stamps[-1].isoformat(),
                       count=len(rows),flagged=sum(r["flag"] for r in rows),p20="%.5f"%ref,
                       thread=sum(r["flags"][0] for r in rows),
                       process=sum(r["flags"][1] for r in rows),
                       probe=sum(r["flags"][2] for r in rows))



def bands(p):
    yield "all"
    yield p["band"]
    if p["band"].startswith("riid"):
        yield "sparse"
    yield "complete" if p["vector_B"]==p["payload_B"] else "stopped"
    yield "scalar-all" if p["scanned"]==p["payload_B"] else "scalar-stopped"
    yield "short" if int(p["k"])<=512 else "multi"


def analyze(check):
    tests = profile()
    records = defaultdict(list)
    audit_rows, times = [], []
    for series in (1,2,3):
        with gzip.open(DEST/f"pack{series}.csv.gz","rt") as f:
            groups, summary = audit(list(csv.DictReader(f)),series)
        if audit_rows:
            require(datetime.fromisoformat(audit_rows[-1]["last"]) <
                    datetime.fromisoformat(summary["first"]), "overlap")
        audit_rows.append(summary)
        for key,group in sorted(groups.items()):
            case = key[0]
            p = tests[case][1]
            for method in METHODS:
                data = [g[method] for g in group.values()]
                r = dict(series=series, case=case, method=method, left_B=data[0]["left_B"],
                         packed_B=p["payload_B"], scalar_B=p["scanned"], vector_B=p["vector_B"],
                         flags=sum(q["flag"] for q in data), samples=len(data))
                for clock in CLOCKS:
                    r[clock] = "%.6f" % median(elapsed(q,clock) for q in data)
                times.append(r)
            for pair in CONTRASTS:
                a,b = pair.split("/")
                records["pack",case,1,a,b].append(compare(group,PAIRS,a,(b,)))
    require(len(records)==len(tests)*len(CONTRASTS) and all(len(v)==3 for v in records.values()),
            "contrasts")
    detail, filters = combine(records)
    strata = defaultdict(list)
    for d in detail:
        for band in bands(tests[d["case"]][1]):
            strata["pack",band,1,d["method"],d["reference"]].append(d)
    outcomes = list(summarize(strata))
    for label, values in (("audit",audit_rows), ("times",times), ("stability",detail),
                          ("filters",filters), ("groups",outcomes)):
        save(DEST/(label+".csv"),values,check)
    print(sum(r["count"] for r in audit_rows), "intervals,", len(detail),
          "contrasts,", len(outcomes), "groups")


if __name__=="__main__":
    ap=argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--check",action="store_true")
    analyze(ap.parse_args().check)
