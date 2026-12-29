"""Repeat the ternary scanner trial at separated times using the same binary."""
import argparse
import csv
import gzip
from collections import Counter, defaultdict
from datetime import datetime

from single import probes
from tern_classify import METHODS, CONTRASTS, audit, bands, profile
from tern_groups import summarize
from tern_load import RULES, combine, compare, eligibility
from tern_product import ROOT, flag, require, save

DEST = ROOT/"revisit"
PASSES = 6
PAIRS = 4
FIRST = 4
SERIES = 3


def blocks(index):
    first = FIRST+PASSES*index
    return tuple(range(first,first+PASSES))


def by_visit(groups, a, b):
    """Pool pair ratios, but require accepted pairs from distinct visits."""
    require(len(groups)==PASSES, "visit count")
    seen, half = Counter(), Counter()
    joined = {}
    for visit, group in enumerate(groups):
        flags = []
        require(len(group)==2*PAIRS,"pair count")
        for j in range(PAIRS):
            for side in range(2):
                joined[visit*PAIRS+j,side] = group[j,side]
            flags.append(eligibility([group[j,d][name] for d in (0,1) for name in (a,b)]))
        half["first"] += int(visit < PASSES//2 and any(u for u,v in flags))
        half["spread"] += int(any(u for u,v in flags[:PAIRS//2]))
        seen["series"] += int(any(u for u,v in flags))
        seen["local"] += int(any(v for u,v in flags))
        seen["common"] += int(any(u and v for u,v in flags))
    record = compare(joined,PASSES*PAIRS,a,(b,))
    for rule in RULES:
        if seen[rule]<2:
            record[rule] = ()
        require(bool(record[rule])==(seen[rule]>=2), "coverage")
    counts = dict(first_visits=half["first"],spread_visits=half["spread"],
                  good=record["both"]+record["series_only"],
                  local=record["both"]+record["local_only"],common=record["both"])
    return record, dict(**counts,**{rule+"_visits":seen[rule] for rule in RULES})


def ordered_block(raw, ix):
    require(tuple(raw)==blocks(ix), "missing file or visit order")
    audit_rows = []
    joined = defaultdict(list)
    endpoints = []
    for visit,rows in raw.items():
        groups, record = audit(rows,visit,PAIRS)
        if audit_rows:
            require(datetime.fromisoformat(audit_rows[-1]["last"]) <
                    datetime.fromisoformat(record["first"]), "overlap")
        audit_rows.append(record)
        for key,g in groups.items():
            joined[key[0]].append(g)
        endpoints.extend(x for r in rows for x in probes(r))
    require(len(endpoints)==2*PASSES*132*PAIRS*2*len(METHODS),"endpoint count")
    # Re-evaluate *all* observations against the p20 of the full
    # macro series. Keep the per-file p20 for diagnosis only.
    ref = sorted(endpoints)[len(endpoints)//5]
    for record,rows in zip(audit_rows,raw.values(),strict=True):
        for r in rows:
            r["flags"]=flag(r,ref)
            r["flag"]=any(r["flags"])
        record.update(block=ix+1,block_p20="%.5f"%ref,
                      block_flagged=sum(r["flag"] for r in rows),
                      block_probe=sum(r["flags"][2] for r in rows))
    return joined,audit_rows


def changes(these, before):
    def key(r):
        return (r["case"],r["method"],r["reference"])
    index = {key(r):r for r in before}
    require(len(index)==len(before)==len(these) and set(index)=={key(r) for r in these},
            "cohort mismatch")
    for r in these:
        old = index[key(r)]
        yield dict(case=r["case"],method=r["method"],reference=r["reference"],
                   raw_before=old["raw"],raw_after=r["raw"],
                   decision_before=old["series_result"],decision_after=r["series_result"],
                   clean_before=old["series"],clean_after=r["series"])


def analyze(check):
    book = profile()
    records = defaultdict(list)
    audits, coverage = [], []
    for ix in range(SERIES):
        raw = {}
        for visit in blocks(ix):
            with gzip.open(DEST/f"pack{visit}.csv.gz","rt") as f:
                raw[visit]=list(csv.DictReader(f))
        joined,log=ordered_block(raw,ix)
        if audits:
            require(datetime.fromisoformat(audits[-1]["last"]) <
                    datetime.fromisoformat(log[0]["first"]), "block overlap")
        audits.extend(log)
        for case, groups in sorted(joined.items()):
            for pair in CONTRASTS:
                a,b = pair.split("/")
                record,valid = by_visit(groups,a,b)
                records["pack",case,1,a,b].append(record)
                coverage.append(dict(block=ix+1,case=case,method=a,reference=b,**valid))
        del joined,raw
    require(len(records)==132*len(CONTRASTS) and all(len(v)==SERIES for v in records.values()),
            "contrasts")
    detail,filters = combine(records)
    strata=defaultdict(list)
    for d in detail:
        for band in bands(book[d["case"]][1]):
            strata["pack",band,1,d["method"],d["reference"]].append(d)
    with (ROOT/"classify/stability.csv").open() as f:
        deltas = list(changes(detail,list(csv.DictReader(f))))
    for label,values in (("audit",audits),("coverage",coverage),("stability",detail),
                         ("filters",filters),("groups",list(summarize(strata))),("changes",deltas)):
        save(DEST/(label+".csv"),values,check)
    print(sum(row["count"] for row in audits), "intervals,",len(detail),"comparisons,",
          sum(row["block_flagged"] for row in audits),"flagged")


if __name__=="__main__":
    ap=argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--check",action="store_true")
    analyze(ap.parse_args().check)
