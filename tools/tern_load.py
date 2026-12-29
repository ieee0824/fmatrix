"""Keep the series-wide load filter and compare it with local quartet stability."""
import argparse
import csv
import gzip
import math
from collections import Counter, defaultdict
from statistics import median

from single import collect, probes
from tern_product import CLOCKS, ROOT, SCHEDULES, audit, elapsed, require, save
from tern_series import calculate, classify, contrasts

RULES = ("series", "local", "common")


def eligibility(samples):
    # The absolute duration of the fixed work can drift even if all
    # endpoints agree. Keep this test separate from the original p20.
    endpoints = [v for sample in samples for v in probes(sample)]
    stable = (max(endpoints) <= 1.10 * min(endpoints)
              and not any(any(s["flags"][:2]) for s in samples))
    return not any(s["flag"] for s in samples), stable


def compare(group, count, method, refs):
    counts = Counter()
    by_rule = defaultdict(list)
    for i in range(count):
        halves = [group[i, side] for side in (0, 1)]
        a, b = eligibility([g[x] for g in halves for x in (method, *refs)])
        counts[(a, b)] += 1
        values = []
        for clock in CLOCKS:
            # With several references, charge the fastest separately
            # for each direction, each pair and each clock.
            ratios = [min(elapsed(g[r], clock) for r in refs) / elapsed(g[method], clock)
                      for g in halves]
            values.append(math.sqrt(ratios[0] * ratios[1]))
        for rule, take in (("raw", True), ("series", a), ("local", b), ("common", a and b)):
            if take:
                by_rule[rule].append(values)
    record = dict(both=counts[True, True], series_only=counts[True, False],
                  local_only=counts[False, True], excluded=counts[False, False])
    for rule in ("raw", *RULES):
        valid = by_rule[rule]
        record[rule] = tuple(map(median, zip(*valid))) if len(valid) >= 2 else ()
    return record


def comparisons(suite, n, k, group):
    pairs = contrasts(suite, n, k)
    for key in pairs:
        a, b = key.split("/")
        yield a, b, (b,)
    refs = [ref for ref in ("pinned", "vec8", "tile8") if ref in group]
    if "dense" in group and len(refs) == 1:
        for method in ("carry", "balanced", "span", "halves", "six", "base4", "over5", "over6", "short", "over84",
                       "b48", "f40", "s30", "o30", "o40", "added", "direct",
                       "look", "shift", "look30", "sh30", "look40", "sh40", "nine18", "nine36", "pair", "cover", "route", "fringe",
                       "apart", "pairs", "together", "linear", "splitlookup", "repair", "orient", "signedcsr", "indexed", "indexedall",
                       "delayed", "pairfix"):
            if method == "pair" and suite not in ("nine4","cover4"):  # Preserve the archived spans comparisons.
                continue
            if method in group and method+"/dense" in pairs and method+"/"+refs[0] in pairs:
                yield method, "best8", ("dense", refs[0])
                if "row8" in group and method+"/row8" in pairs:
                    yield method, "all8", ("dense", refs[0], "row8")


def show(xs):
    return "%.6f" % median(xs) if xs else ""


def combine(records):
    outcomes, index = [], defaultdict(list)
    for (phase, case, n, method, ref), values in sorted(records.items()):
        row = dict(phase=phase, case=case, n=n, method=method, reference=ref,
                   raw=show([q["raw"][0] for q in values]))
        for key in ("both", "series_only", "local_only", "excluded"):
            row[key] = sum(q[key] for q in values)
        for rule in RULES:
            covered = all(q[rule] for q in values)
            ratios = [x for q in values for k in ("raw",rule) for x in q[k]]
            row[rule] = show([q[rule][0] for q in values]) if covered else ""
            row[rule+"_result"] = classify(covered, ratios)
        outcomes.append(row)
        index[phase,n,method,ref].append(row)
    summary = []
    for (phase,n,method,ref), rows in sorted(index.items()):
        for rule in RULES:
            shape = [r for r in rows if r[rule]]
            decisions = Counter(r[rule+"_result"] for r in rows)
            summary.append(dict(phase=phase,n=n,method=method,reference=ref,filter=rule,
                                cases=len(rows),usable=len(shape),all_wall=show([float(r["raw"]) for r in rows]),
                                same_wall=show([float(r["raw"]) for r in shape]),
                                clean_wall=show([float(r[rule]) for r in shape]),
                                faster=decisions["faster"],slower=decisions["slower"],
                                held=decisions["held"],insufficient=decisions["insufficient"],
                                **{k:sum(r[k] for r in rows) for k in
                                   ("both","series_only","local_only","excluded")}))
    return outcomes, summary


def check_primary(folder, detail):
    with (folder/"paired.csv").open() as f:
        primary = {(r["phase"],r["case"],r["method"],r["reference"]):r for r in csv.DictReader(f)}
    for row in detail:
        if row["reference"] in ("best8", "all8"):
            continue
        prior = primary.pop((row["phase"],row["case"],row["method"],row["reference"]))
        require((row["raw"],row["series"],row["series_result"]) ==
                (prior["raw"],prior["clean"],prior["result"]), "primary contrast mismatch")
    require(not primary, "unreplayed primary contrasts")


def stability(suite, check, root=ROOT, offsets=None):
    data = defaultdict(list)
    folder = root/suite
    for phase, runs, pairs in SCHEDULES[suite][2]:
        start = (offsets or {}).get(phase,0)
        for i in range(start+1, start+runs+1):
            with gzip.open(folder/f"{phase}{i}.csv.gz", "rt") as f:
                rows = list(csv.DictReader(f))
            audit(rows,suite,phase,i,pairs)
            for key,group in collect(rows).items():
                first = group[0,0]
                n,k = [int(first["auto"][x]) for x in ("n","k")]
                for a,b,refs in comparisons(suite,n,k,first):
                    data[phase,key[0],n,a,b].append(compare(group,pairs,a,refs))
    detail, summary = combine(data)
    check_primary(folder, detail)
    save(folder/"stability.csv", detail, check)
    save(folder/"filters.csv", summary, check)
    print(suite, len(detail), "load sensitivity decisions")


def repeat(suites, check):
    periods = []
    for suite in suites:
        prior, spans = calculate(suite,True)
        offsets = {phase:runs for phase,runs,_ in SCHEDULES[suite][2]}
        root = ROOT/"rerun"
        meta, more = calculate(suite,check,root,offsets)
        require(meta == prior and max(e for s,e in spans)<min(s for s,e in more), "rerun provenance")
        for start,end in (*spans,*more):
            require(all(end < a or start > b for a,b in periods), "overlapping trials")
            periods.append((start,end))
        stability(suite,check,root,offsets)


if __name__=="__main__":
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("suite", nargs="+", choices=sorted(set(SCHEDULES)-{"pilot"}))
    ap.add_argument("--check", action="store_true")
    ap.add_argument("--rerun", action="store_true")
    args = ap.parse_args()
    if args.rerun:
        repeat(args.suite,args.check)
    else:
        for suite in args.suite:
            stability(suite,args.check)
