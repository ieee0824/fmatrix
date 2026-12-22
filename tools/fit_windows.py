"""Fit fixed widths and whole trees in separately shuffled windows."""
import argparse
import csv
from pathlib import Path
import random

import fit_report
import paired_windows
from residual_report import audit, save
from single import collect, ratio_stats

PAIRS = 5
WINDOWS = 3


def schedule():
    tests = [(label, k, query)
             for label,k in (("normal",4096), ("q11",1280), ("down23",4480),
                             ("mnist",784), ("repeat",1024))
             for query in ("16", "32", "128", "512", "row", "tree32", "tree512")]
    for w in range(WINDOWS):
        batch = list(tests)
        random.Random(20277114+w).shuffle(batch)
        for pos, (label,k,query) in enumerate(batch):
            yield dict(window=w, position=pos, case=f"{label}-32x{k}-{query}",
                       spec=f"{label}:{k}", seed=20270114, order=20277214+100*w+pos,
                       query=query, methods="sweep,chord"+(",separate" if query.startswith("tree") else ""))


def summaries(folder):
    with (folder/"raw.csv").open(newline="",encoding="utf8") as f:
        groups = collect(csv.DictReader(f))
    with (folder/"plan.csv").open(newline="",encoding="utf8") as f:
        plan = list(csv.DictReader(f))
    if len(groups) != len(plan) or plan != [{k:str(v) for k,v in j.items()} for j in schedule()]:
        raise ValueError("unexpected schedule")
    details, ratios, health, cases = [], [], [], {}
    for item in plan:
        key = item["case"],item["seed"],item["order"],"",""
        group = groups[key]
        if any(r["window"] != item["window"] for batch in group.values() for r in batch.values()):
            raise ValueError("unexpected window")
        if len(group) != 2*PAIRS or set(group[0,0]) != set(item["methods"].split(",")):
            raise ValueError("incomplete experiment")
        fit_report.check(key,group)
        details.append(audit("window"+item["window"],key,group))
        cases.setdefault(key[0],[]).append(group)
    for case, blocks in cases.items():
        joint = {(w*PAIRS+i,d):v for w,group in enumerate(blocks) for (i,d),v in group.items()}
        if len(joint) != 2*PAIRS*WINDOWS:
            raise ValueError("incomplete windows")
        key = case, plan[0]["seed"], "", "", ""
        health.append(audit("fit",key,joint))
        first = joint[0,0]
        for batch in joint.values():
            for name, r in batch.items():
                if any(r[k] != first[name][k] for k in ("relative_w", "segments","reconstructed_diff",
                                                       "max_abs","normalized_loss_diff","weights")):
                    raise ValueError("changed estimates")
        comparisons = [("chord","sweep")]
        if "separate" in first:
            comparisons += [("chord","separate"),("separate","sweep")]
            for k in ("relative_w","segments","reconstructed_diff","max_abs","normalized_loss_diff"):
                if first["chord"][k] != first["separate"][k]:
                    raise ValueError("merge changed precision")
        for name,ref in comparisons:
            windows = [ratio_stats(group,name,ref)["speed"] for group in blocks]
            r = first[name]
            ratios.append(dict(case=case, seed=key[1], **ratio_stats(joint,name,ref),
                               min_window=min(windows), max_window=max(windows),
                               **{k:r[k] for k in ("weights","segments","relative_w",
                                                     "normalized_loss_diff","reconstructed_diff")},
                               min_alloc=min(int(g[0,0][name]["alloc_once"]) for g in blocks),
                               max_alloc=max(int(g[0,0][name]["alloc_once"]) for g in blocks)))
    save(folder/"window-audit.csv",details)
    save(folder/"audit.csv",health)
    save(folder/"paired.csv",ratios)


if __name__=="__main__":
    ap=argparse.ArgumentParser(description=__doc__)
    ap.add_argument("directory",type=Path)
    ap.add_argument("--run",type=Path)
    args=ap.parse_args()
    if args.run:
        paired_windows.run(args.directory,args.run,schedule(),
                           lambda j:["-cases",j["spec"],"-fit-query",j["query"],"-fit-rows","32"],
                           pairs=PAIRS, rights=1)
    summaries(args.directory)
