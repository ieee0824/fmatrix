"""Use the fastest measured control subject to the candidate's prepared byte budget."""
import argparse
from collections import defaultdict
from pathlib import Path
from statistics import median

from armprobe.report import require
from chain_native import csv_text
import chain_native_report as paired
import contest_arm as arm
import contest_common as cm
import contest_native_report as host
from contest_native import DIRECT
import scan_common as sc
import single

BASE = ("dense", "csr", "words-8", "right-paired-8")
HOST = BASE+("local-chain", "csr3")
EXTENDED = HOST+("base-8", "paired-8", "walk-8")
TRIALS = ("gather-paired", "partial", "refpack", "route-compact",
          "palette", "palette-direct", "spacing-min")


def control(options, prices, time):
    return min(options, key=lambda k: (time[k], prices[k], k))


def strong(row):
    return (row["enough"] == 1 and float(row["min_window"]) > 1
            and float(row["speed"]) >= 1.05 and float(row["stable"]) >= 1.05)


def compare(method, base, prices, time, blocks=None):
    allowance = prices[method]
    limit = min(prices[b] for b in base)
    options = [k for k in base if prices[k] <= allowance]
    r = dict(method=method, total_B=allowance, lowest_base_B=limit,
             under_all=int(allowance < limit), candidates=len(options))
    measures = None
    if blocks is not None:
        measures = {b: paired.measure(blocks, method, b) for b in base}
    for prefix, keys in (("open", base), ("capped", options)):
        name = control(keys, prices, time) if keys else None
        speed = measures[name]["speed"] if name and measures else (
            f"{time[name]/time[method]:.8f}" if name else "NA")
        cols = dict(reference=name or "none", reference_B=prices[name] if name else "NA",
                    ratio=speed, win=int(float(speed) > 1) if name else "NA")
        if measures:
            cols.update(strong=int(strong(measures[name])) if name else "NA",
                        beats_all=int(all(strong(measures[b]) for b in keys)) if name else "NA")
        r.update({prefix+"_"+k: v for k, v in cols.items()})
    return r


def native(cases, base=HOST, trials=TRIALS):
    for name, blocks in sorted(cases.items()):
        plans = blocks[0][0, 0]
        size = {k: int(r["work_B"])+int(r["left_B"]) for k, r in plans.items()}
        time = {k: median(single.pair_time(w, i, k) for w in blocks
                          for i in range(len(w)//2)) for k in plans}
        for method in trials:
            yield name, compare(method, base, size, time, blocks)


def guest(cases, base=BASE, trials=TRIALS):
    for name, plans in sorted(cases.items()):
        size = {k: t["fresh"]["retained_B"]+t["fresh"]["work_B"] for k, t in plans.items()}
        cost = {k: t["fresh"]["insns"] for k, t in plans.items()}
        for method in trials:
            yield name, compare(method, base, size, cost)


def summarize(refs, samples):
    rows = []
    groups = defaultdict(list)
    for name, detail in samples:
        s = refs[name]["suite"]
        row = dict(suite=s, case=name, **detail)
        rows.append(row)
        for group in sorted({s, cm.cohort(s)}):
            groups[group, row["method"]].append(row)
    totals = []
    for (s, method), cases in sorted(groups.items()):
        under = sum(r["under_all"] for r in cases)
        r = dict(suite=s, method=method, cases=len(cases), under_all=under,
                 ratio_to_smallest=cm.median_ratio((x["total_B"], x["lowest_base_B"]) for x in cases))
        for prefix in ("open_", "capped_"):
            compared = [x for x in cases if x[prefix+"ratio"] != "NA"]
            require(len(compared) == (len(cases) if prefix == "open_" else len(cases)-under),
                    "missing reference")
            r[prefix+"cases"] = len(compared)
            r[prefix+"ratio"] = (f"{median(float(x[prefix+'ratio']) for x in compared):.8f}"
                                 if compared else "NA")
            for key in ("win", "strong", "beats_all"):
                if prefix+key in cases[0]:
                    r[prefix+key] = sum(x[prefix+key] for x in compared)
        totals.append(r)
    return {"budget.csv": csv_text(rows), "budget-groups.csv": csv_text(totals)}


def render(folder, is_native, extended=False, mode="contest"):
    if mode in DIRECT:
        module = DIRECT[mode]
        refs = module.archive()
        if is_native:
            samples = native(host.load(folder, refs, mode), module.controls(True), module.TRIALS)
        else:
            with (folder/"unified.csv").open() as f:
                trials = module.GUEST_TRIALS if mode == "cursor" else module.TRIALS
                samples = guest(arm.read(f, refs, mode), module.controls(), trials)
        return summarize(refs, samples)
    refs = cm.archive()
    if is_native:
        samples = native(host.load(folder, refs), EXTENDED if extended else HOST)
    else:
        with (folder/"unified.csv").open() as f:
            samples = guest(arm.read(f, refs))
    files = summarize(refs, samples)
    if extended:
        return {k.replace("budget", "extended"): v for k,v in files.items()}
    return files


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--native", action="store_true")
    p.add_argument("--extended", action="store_true", help="post hoc check with three extra M2 controls")
    p.add_argument("--dir", type=Path)
    p.add_argument("--mode", choices=("contest", *DIRECT), default="contest")
    p.add_argument("--check", action="store_true")
    args = p.parse_args()
    if args.extended and (not args.native or args.mode != "contest"):
        p.error("--extended requires --native --mode contest")
    folder = args.dir or sc.folder(args.mode, args.native)
    for key, text in render(folder, args.native, args.extended, args.mode).items():
        path = folder/key
        if args.check:
            require(path.read_text() == text, "differs: "+str(path))
        else:
            path.write_text(text)


if __name__ == "__main__":
    main()
