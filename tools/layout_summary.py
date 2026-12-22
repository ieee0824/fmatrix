"""Select layouts on three passes and compare only within the omitted pass."""
import argparse
import csv
from pathlib import Path
from statistics import median

from layout_windows import DENSE, TEST, schedule
from residual_report import save
from single import collect, pair_time, ratio_stats
from tile_windows import check

CHOICES = {
    "tile": ("tile",),
    "prefix": ("prefix",),
    "int4": ("tile", "prefix"),
    "int8": ("tilebytes", "bytes"),
}
# These quantities do not describe a single fixed implementation if
# the selected method changes from one pass to another.
OMIT = {"input_bytes", "scratch_bytes", "products", "restore_adds", "max_abs",
        "max_scaled", "retained_bytes", "route", "fp_exact"}


def choose(blocks, candidates, exclude=None):
    """Use raw pair times, with the candidate order as the only tie break."""
    def score(name):
        return median(pair_time(g, i, name)
                      for w, g in enumerate(blocks) if w != exclude
                      for i in range(len(g)//2))
    return min(candidates, key=score)


def matched(blocks, methods, refs):
    """Alias two methods per pass without changing the probe population."""
    if len(methods) != len(blocks) or len(refs) != len(blocks):
        raise ValueError("one selection per pass required")
    joint = {}
    offset = 0
    for g, name, ref in zip(blocks, methods, refs):
        if name == ref or not {name, ref} <= set(g[0, 0]):
            raise ValueError("selected missing or coincident methods")
        labels = {name: "chosen", ref: "control"}
        for (i, d), records in g.items():
            joint[offset+i, d] = {labels.get(k, k): v for k, v in records.items()}
            if len(joint[offset+i, d]) != len(records):
                raise ValueError("alias collision")
        offset += len(g)//2
    return {k:v for k, v in ratio_stats(joint, "chosen", "control").items() if k not in OMIT}


def evaluate(case, blocks):
    if len(blocks) != 4:
        raise ValueError("expected four passes")
    orders = list(range(len(blocks)))
    held_dense = [choose(blocks, DENSE, w) for w in orders]
    best_dense = choose(blocks, DENSE)
    for label, candidates in CHOICES.items():
        names = [choose(blocks, candidates, w) for w in orders]
        best = choose(blocks, candidates)
        # A descriptive full-data comparison is reported separately.
        oracle = matched(blocks, [best]*4, [best_dense]*4)
        fixed = matched(blocks, names, ["blas"]*4)
        totals = matched(blocks, names, held_dense)
        held = [matched([blocks[w]], [names[w]], [held_dense[w]]) for w in orders]
        totals.update(method=label, reference="selected-blas")
        row = dict(case=case, **totals, min_window=min(s["speed"] for s in held),
                   max_window=max(s["speed"] for s in held),
                   choices=" ".join(names), controls=" ".join(held_dense),
                   full_method=best, full_reference=best_dense, full_speed=oracle["speed"],
                   default_speed=fixed["speed"])
        windows = []
        for w, test in enumerate(held):
            test.update(method=names[w], reference=held_dense[w])
            windows.append(dict(case=case, family=label, window=w, **test))
        yield row, windows


def load_jobs(folder, study):
    with open(folder/"plan.csv", newline="", encoding="utf8") as f:
        jobs = list(csv.DictReader(f))
    if jobs != [{k:str(v) for k, v in spec.items()} for spec in schedule(study)]:
        raise ValueError("mismatched layout schedule")
    with open(folder/"raw.csv", newline="", encoding="utf8") as f:
        groups = collect(csv.DictReader(f))
    if len(jobs) != len(groups):
        raise ValueError("unexpected number of experiments")
    cases = {}
    for spec in jobs:
        key = spec["case"], spec["seed"], spec["order"], "", ""
        g = groups[key]
        if len(g) != 12 or set(g[0, 0]) != set(TEST+DENSE):
            raise ValueError("incomplete experiment")
        if any(r["window"] != spec["window"] for records in g.values() for r in records.values()):
            raise ValueError("wrong held-out pass")
        check(key, g)
        passes = cases.setdefault(key[0], [])
        if int(spec["window"]) != len(passes):
            raise ValueError("nonconsecutive passes")
        passes.append(g)
    return cases


def summarize(folder, study):
    summary, passes, widths = [], [], []
    for case, blocks in load_jobs(folder, study).items():
        for row, held in evaluate(case, blocks):
            summary.append(row)
            passes.extend(held)
        # A separate descriptive comparison, against the integer byte
        # methods chosen on the same training passes as the four-bit ones.
        left = [choose(blocks, CHOICES["int4"], w) for w in range(4)]
        right = [choose(blocks, CHOICES["int8"], w) for w in range(4)]
        result = matched(blocks, left, right)
        result.update(method="int4", reference="int8")
        widths.append(dict(case=case, **result, choices=" ".join(left),
                           controls=" ".join(right)))
    save(folder/"selected.csv", summary)
    save(folder/"held-out.csv", passes)
    save(folder/"widths.csv", widths)


if __name__ == "__main__":
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("folder", type=Path)
    ap.add_argument("--study", default="layout")
    args = ap.parse_args()
    summarize(args.folder, args.study)
