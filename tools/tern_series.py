"""Compare the matched M2 ternary trials, preserving both orderings."""
import argparse
import csv
import gzip
from collections import Counter, defaultdict
from statistics import median

from single import collect
from tern_product import CLOCKS, ROOT, SCHEDULES, audit, elapsed, paired, report, save


def contrasts(suite, n, k=None):
    if suite == "patch":
        spec = "tile8" if n==2 else "pinned" if k==128 else "vec8"
        pairs = ["alias/auto","copypairfix/pairfix","fastrepair/repair","delayed/fastrepair",
                 "pairfix/delayed","pairfix/fastrepair","pairfix/repair","scan64/look40",
                 "look40/look30","b48/b16","nine36/nine18"]
        pairs += [a+"/"+b for a in ("repair","fastrepair","delayed","pairfix")
                  for b in ("look40","scan64","signedcsr","b48","nine36")]
        return pairs+[a+"/"+b for a in ("repair","delayed","pairfix","look40","signedcsr","b48","nine36")
                      for b in ("auto","row8","dense",spec)]
    if suite == "routing":
        spec = "tile8" if n==2 else "pinned" if k==128 else "vec8"
        pairs = ["alias/auto","copyindex/indexed","scan64/linear","indexed/scan64",
                 "indexed/indexedall","indexed/indexlookup","indexlookup/look40",
                 "indexedall/scan64","indexedall/look40","linear/look40","scan64/look40",
                 "repair/look40","orient/look40","look40/look30","b48/b16","nine36/nine18"]
        pairs += ["indexed/"+b for b in ("linear","look40","orient","repair","signedcsr","b48","nine36")]
        return pairs+[a+"/"+b for a in ("indexed","indexedall","look40","repair","orient","b48","nine36","signedcsr")
                      for b in ("auto","row8","dense",spec)]
    if suite == "rescue":
        spec = "tile8" if n==2 else "pinned" if k==128 else "vec8"
        pairs = ["alias/auto","copyorient/orient","orient/orientlookup","orientlookup/look40",
                 "orient/repair","linear/look40","repair/linear","orient/linear"]
        pairs += [a+"/"+b for a in ("repair","orient")
                  for b in ("look40","signedcsr","b48","nine36")]
        return pairs+[a+"/"+b for a in ("linear","repair","orient","signedcsr","look40","b48","nine36")
                      for b in ("auto","row8","dense",spec)]
    if suite == "linear":
        spec = "tile8" if n==2 else "pinned" if k==128 else "vec8"
        pairs = ["alias/auto","copylinear/linear","linear/splitlookup","splitlookup/look40",
                 "linear/look40","linear/look30","linear/sh40","linear/b48","linear/nine36",
                 "sh40/look40","look40/look30"]
        return pairs+[a+"/"+b for a in ("linear","splitlookup","look40","sh40","b48","nine36")
                      for b in ("auto","row8","dense",spec)]
    if suite in ("together","together4"):
        base = "nine18" if n==4 else "nine36"
        spec = "tile8" if n!=1 else "pinned" if k==128 else "vec8"
        ctrl = ("auto","dense",spec) if n==4 else ("auto","dense","row8",spec)
        pairs = ["alias/auto","copytogether/together","apart/fringe","pairs/fringe",
                 "together/fringe","together/apart","pairs/apart","together/pairs",
                 "together/route","together/cover","together/"+base,"fringe/"+base,
                 "fringe/route","fringe/cover","route/"+base,"cover/"+base]
        return pairs+[a+"/"+b for a in ("fringe","apart","pairs","together",base,"route") for b in ctrl]
    if suite in ("fringe","fringe4"):
        base = "nine18" if n==4 else "nine36"
        spec = "tile8" if n!=1 else "pinned" if k==128 else "vec8"
        ctrl = ("auto","dense",spec) if n==4 else ("auto","dense","row8",spec)
        pairs = ["alias/auto","copyfringe/fringe","fringe/fringe128","fringe/"+base,
                 "fringe128/"+base,"fringe/route","fringe/cover","route/"+base,"cover/"+base]
        if n!=4:
            pairs.append("nine36/nine18")
        return pairs+[a+"/"+b for a in ("fringe","route","cover",base) for b in ctrl]
    if suite in ("edgerule","edgerule4"):
        base = "nine18" if n==4 else "nine36"
        ctrl = ("auto","dense","tile8") if n==4 else ("auto","dense","row8","vec8" if n==1 else "tile8")
        pairs = ["alias/auto","copycover/cover","route/cover","route/"+base,"cover/"+base]
        if n!=4:
            pairs.append("nine36/nine18")
        return pairs+[a+"/"+b for a in ("route","cover",base) for b in ctrl]
    if suite=="cover":
        ctrl="tile8" if n==2 else "pinned" if k==128 else "vec8"
        pairs=["alias/auto","copycover/cover","nine36/nine18","s30/s10","o30/s30","b48/b16",
               "cover/nine36","cover/nine18","cover/b48","cover/s30","cover/o30","nine36/s30","nine36/b48"]
        if n==1 and k==128:
            pairs.extend(["cover/balanced","nine36/balanced"])
        return pairs+[a+"/"+b for a in ("cover","nine36","o30","b48","s30")
                      for b in ("auto","dense","row8",ctrl)]
    if suite=="cover4":
        pairs=["alias/auto","copycover/cover","cover/nine18","cover/pair","cover/base4","cover/six",
               "cover/over6","nine18/pair","over6/six","pair/base4"]
        return pairs+[a+"/"+b for a in ("cover","nine18","pair","over6")
                      for b in ("auto","dense","tile8")]
    if suite=="nine":
        ctrl="tile8" if n==2 else "pinned" if k==128 else "vec8"
        pairs=["alias/auto","same9/nine18","nine36/nine18","b48/b16","s30/s10","look30/sh30",
               "s30/b48","look30/s30","look30/b48","row8/dense","row8/"+ctrl,ctrl+"/dense"]
        trials=("nine18","nine36")
        pairs.extend(a+"/"+b for a in trials for b in ("b16","b48","s10","s30","look30","sh30","carry"))
        if k==128:
            pairs.extend(a+"/balanced" for a in (*trials,"b48"))
        return pairs+[a+"/"+b for a in (*trials,"b48","s30","look30","sh30","carry")
                      for b in ("auto","row8","dense",ctrl)]
    if suite=="nine4":
        pairs=["alias/auto","same9/nine18","pair/base4","look/shift","look/base4",
               "look/pair","halves/pair","short/pair","tile8/dense"]
        controls=("pair","base4","look","shift","halves","six","short")
        pairs.extend("nine18/"+b for b in controls)
        return pairs+[a+"/"+b for a in ("nine18",*controls) for b in ("auto","dense","tile8")]
    if suite=="radix":
        ctrl="tile8" if n==2 else "pinned" if k==128 else "vec8"
        pairs=["alias/auto","same30/look30","look10/sh10","look30/sh30","look40/sh40",
               "look30/look10","look40/look10","look40/look30","sh30/sh10","sh40/sh10","sh40/sh30",
               "b48/b16","s30/s10","f40/f10","s30/carry","s30/b48","f40/b48","f40/s30",
               "row8/dense","row8/"+ctrl,ctrl+"/dense"]
        trials=("look30","sh30","look40","sh40")
        if k==128:
            pairs.extend(name+"/balanced" for name in (*trials,"b48"))
        pairs.extend(a+"/"+b for a in trials for b in ("s30","f40","b48","carry"))
        return pairs+[a+"/"+b for a in (*trials,"s30","b48","f40","carry")
                      for b in ("auto","row8","dense",ctrl)]
    if suite=="radwide":
        pairs=["alias/auto","samelook/look","look/shift","halves/six","short/halves",
               "halves/base4","short/base4","six/base4","tile8/dense"]
        pairs.extend(a+"/"+b for a in ("look","shift") for b in ("halves","short","base4","six"))
        return pairs+[a+"/"+b for a in ("look","shift","six","short","halves","base4")
                      for b in ("auto","dense","tile8")]
    if suite=="sum2":
        pairs=["alias/auto","again/added","added/direct","added/auto","direct/auto",
               "added/dense","added/tile8","direct/dense","direct/tile8","tile8/dense",
               "added/row8","direct/row8","row8/dense","row8/tile8"]
        if k%128==0:
            pairs.extend(name+"/"+ref for name in ("b48","s30","f40") for ref in ("added","dense","tile8","row8"))
        return pairs
    if suite in ("strips","stripedge"):
        ctrl="tile8" if n==2 else "pinned" if k==128 else "vec8"
        tests=["b48","f40","s30","carry"]
        pairs=["alias/auto","same48/b48","b48/b16","f40/f10","s30/s10","s30/carry",
               "s10/carry","f40/s30","s30/b48","f40/b48",ctrl+"/dense"]
        if k==128:
            tests.append("balanced")
            pairs.extend(["b48/balanced","b16/balanced"])
        if suite=="stripedge":
            tests.extend(["o30","o40"])
            pairs.extend(["o40/f40","o30/s30","o40/o30","o40/b48","o30/b48"])
        return pairs+[a+"/"+b for a in tests for b in ("auto","dense",ctrl)]
    if suite in ("wing","wingtail"):
        base = ["alias/auto","short/halves","short/six","halves/six","short/auto","base4/auto",
                "short/base4","halves/base4","six/base4","tile8/dense"]
        checked = ["halves","short","six","base4"]
        if suite=="wing":
            base += ["twin/short"]
            if n==4:
                base += ["six/carry","short/carry"]
        else:
            base += ["over5/halves","over6/six","over84/short","over84/over5","over84/over6",
                     "over84/base4","over5/base4","over6/base4","over84/auto"]
            checked += ["over5","over6","over84"]
        return base + [a+"/"+b for a in checked for b in ("dense","tile8")]
    if suite in ("carry", "carrylong"):
        pairs = ["alias/auto", "carry/auto", "carry/dense", "auto/dense"]
        ctrl = "tile8" if n > 1 else ("pinned" if k == 128 else "vec8")
        pairs += ["carry/" + ctrl, ctrl + "/dense"]
        if n == 4 or k == 128:
            alt = "span" if n == 4 else "balanced"
            pairs += ["carry/" + alt, alt + "/dense", alt + "/" + ctrl]
        return pairs
    if suite == "duets":
        base = ["alias/auto", "auto/body", "auto/dense", "balanced/duo", "balanced/body",
                "balanced/dense", "duo/dense"]
        return base + (["balanced/rows", "balanced/pinned", "duo/pinned", "rows/pinned"]
                       if n == 1 else ["balanced/tile8", "duo/tile8"])
    if suite == "spans":
        base = ["alias/auto", "auto/dense", "auto/tile8", "span/auto", "span/dense",
                "span/tile8", "pair/span", "pair/dense", "pair/tile8", "tile8/dense"]
        return base + (["span/wide", "pair/wide"] if k == 128 else [])
    if suite == "edge3":
        return ["alias/auto", "auto/dense", "direct/auto", "direct/dense", "auto/four", "direct/four"]
    if suite == "lanes":
        pairs = ["auto/body", "auto/dense"]
        if n == 1:
            pairs += ["lane/body", "dup/lane", "rows/lane", "rows/body", "rows/pinned", "rows/dense"]
        elif n in (2, 3):
            pairs += ["auto/four", "auto/tile8"]
        else:
            pairs += ["wide/body", "wide/tile8", "wide/dense"]
        return pairs
    if suite == "tails":
        return ["auto/dense", "direct/auto", "direct/dense"]
    if suite == "streaming":
        return (["auto/dense", "auto/vec8"] if n == 1 else
                ["auto/dense", "auto/tile4", "auto/tile8"])
    if suite == "repeat":
        pairs = ["auto/dense", "auto/blas", "auto/vec2"]
        return pairs + (["auto/vec8"] if n == 1 else ["auto/tile8"])
    raise ValueError("suite")


def classify(covered, values):
    if not covered:
        return "insufficient"
    if min(values) > 1.05:
        return "faster"
    if max(values) < 1/1.05:
        return "slower"
    return "held"


def aggregate(entries):
    # A ratio is the reference's time divided by the candidate's.
    # Clocks are kept separate for the gate. No best run is selected.
    tags = []
    summaries = defaultdict(list)
    for (phase, case, m, k, n, name, reference), data in sorted(entries.items()):
        labels = dict(phase=phase, n=n, method=name, reference=reference)
        q = dict(case=case, m=m, k=k, **labels)
        ok = min(r["pairs"] for r in data) >= 2
        raw = [v for r in data for v in r["raw"]]
        clean = [v for r in data for v in r["clean"]]
        ratios = raw + clean
        q.update(series=len(data), min_pairs=min(r["pairs"] for r in data),
                 raw="%.6f" % median(r["raw"][0] for r in data),
                 clean="%.6f" % median(r["clean"][0] for r in data) if ok else "",
                 min_ratio="%.6f" % min(ratios) if ok else "",
                 max_ratio="%.6f" % max(ratios) if ok else "",
                 result=classify(ok, ratios))
        for i, r in enumerate(data, 1):
            for key in ("a_ns", "b_ns"):
                q[key+str(i)] = "%.4f" % r[key]
            q["wall"+str(i)] = "%.6f" % r["raw"][0]
            q["pairs"+str(i)] = r["pairs"]
        tags.append(q)
        summaries[phase, n, name, reference].append(q)
    # Different numbers of series in setup and product logs.
    cols = dict.fromkeys(k for r in tags for k in r)
    stats = []
    for (phase, n, name, ref), rows in sorted(summaries.items()):
        t = Counter(x["result"] for x in rows)
        rates = [float(r["clean"]) for r in rows if r["clean"]]
        stats.append(dict(phase=phase, n=n, method=name, reference=ref, cases=len(rows),
                          all_wall="%.6f" % median(float(r["raw"]) for r in rows),
                          clean_wall="%.6f" % median(rates) if rates else "",
                          faster=t["faster"], slower=t["slower"], held=t["held"],
                          insufficient=t["insufficient"]))
    return [dict.fromkeys(cols, "") | r for r in tags], stats


def matched(detail, summary):
    # Hold the shape population fixed before comparing the effect of flags.
    groups = defaultdict(list)
    keys = ("phase","n","method","reference")
    for row in detail:
        if row["result"] != "insufficient":
            groups[tuple(row[k] for k in keys)].append(row)
    data = []
    for g in summary:
        rows = groups[tuple(g[k] for k in keys)]
        data.append(dict(g, matched_cases=len(rows),
                         matched_wall="%.6f" % median(float(r["raw"]) for r in rows) if rows else ""))
    return data


def calculate(suite, check, root=ROOT, offsets=None):
    meta = report(suite, check, root, offsets)
    entries = defaultdict(list)
    folder = root/suite
    for phase, nruns, pairs in SCHEDULES[suite][2]:
        start = (offsets or {}).get(phase, 0)
        for series in range(start+1, start+nruns+1):
            with gzip.open(folder/f"{phase}{series}.csv.gz", "rt") as f:
                rows = list(csv.DictReader(f))
            audit(rows, suite, phase, series, pairs)
            for key, group in collect(rows).items():
                case = key[0]
                m, k, n = (int(group[0, 0]["auto"][h]) for h in ("m", "k", "n"))
                for comparison in contrasts(suite, n, k):
                    a, b = comparison.split("/")
                    raw, clean = [], []
                    for clock in CLOCKS:
                        v = paired(group, pairs, a, b, clock, True)
                        if v:
                            clean.append(median(v))
                        raw.append(median(paired(group, pairs, a, b, clock, False)))
                    def per_call(name):
                        return median(elapsed(t[name], "wall_ns") for t in group.values())
                    entries[phase, case, m, k, n, a, b].append(
                        dict(raw=raw, clean=clean, a_ns=per_call(a), b_ns=per_call(b), pairs=len(v)))
    detail, summary = aggregate(entries)
    save(folder/"paired.csv", detail, check)
    save(folder/"summary.csv", summary, check)
    if suite in ("duets", "spans", "edge3", "carry", "carrylong", "wing", "wingtail", "strips", "stripedge", "sum2", "radix", "radwide", "nine", "nine4", "cover", "cover4", "edgerule", "edgerule4", "fringe", "fringe4", "together", "together4", "linear", "rescue", "routing", "patch"):
        save(folder/"matched.csv", matched(detail, summary), check)
    print(len(detail), "series decisions", len(summary), "groups")
    return meta


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("suite", choices=sorted(set(SCHEDULES)-{"pilot"}))
    cli.add_argument("--check", action="store_true")
    args = cli.parse_args()
    calculate(args.suite, args.check)
