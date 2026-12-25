"""Audit repeated native comparisons without ever dividing times taken in different studies."""
import argparse
from collections import defaultdict
from statistics import median

from armprobe.report import require
import chain_native as cn
import chain_native_report as paired
import contest_budget as budget
import contest_common as cm
import contest_native as bench
import contest_native_report as host
import scan_common as sc


FOLDER = cm.RESULTS/"chain-repeat"
STUDIES = ("contest", "scans", "rebase", "raw", "joint", "scale", "cut", "share", "price",
           "offers", "bag", "mixbag")
DATA = ("m", "k", "n", "inputs", "answer")
SIZES = ("left_B", "work_B", "ref_left_B", "ref_work_B")
PAIRS = (("right-paired-8", "csr"), ("right-paired-8", "dense"), ("csr3", "csr"),
         ("dense", "csr"))+tuple((m, "csr3") for m in
         ("gather-paired", "modal-min", "scale-pos", "cut-dp256", "share-direct", "prune-choice",
          "bag-sorted", "bag-runs"))+(("bag-runs", "bag-sorted"), ("share-256", "share-direct"))


def unique(refs):
    seen = {}
    for name, r in sorted(refs.items()):
        problem = tuple(str(r[k]) for k in DATA)
        if problem in seen:
            require((seen[problem], name) == ("bcsstm11-binary", "bcsstm11-sign"),
                    "unplanned within-study duplicate")
            continue
        seen[problem] = name
        yield problem, name


def keys(mode, refs):
    names = set(bench.names(mode))
    included = [(a, b) for a, b in PAIRS if a in names and b in names]
    for problem, name in unique(refs):
        for a, b in included:
            yield (a, b)+problem, name


def inventory(studies=STUDIES):
    groups = defaultdict(list)
    for mode in studies:
        for key, name in keys(mode, bench.archive(mode)):
            groups[key].append((mode, name))
    items = []
    for (a, b, *problem), group in sorted(groups.items()):
        if len(group) > 1:
            items.append(dict(method=a, reference=b, **dict(zip(DATA, problem)), studies=len(group),
                              labels=" ".join(mode+"/"+name for mode, name in group)))
    return cn.csv_text(items)


def series(mode):
    refs = bench.archive(mode)
    cases = host.load(sc.folder(mode, True), refs, mode)
    for key, name in keys(mode, refs):
        a, b, *problem = key
        row = paired.measure(cases[name], a, b, include_thread=True)
        keep = SIZES+("speed", "thread_speed", "passed", "enough", "stable", "min_window", "max_window")
        yield key, dict(study=mode, case=name, method=a, reference=b,
                        **dict(zip(DATA, problem)), **{k: row[k] for k in keep},
                        strong=int(budget.strong(row)))


def fixed(x):
    return f"{x:.8f}"


def summarize(rows):
    require(len({x["study"] for x in rows}) == len(rows) >= 2, "not distinct studies")
    require(len({tuple(x[k] for k in SIZES) for x in rows}) == 1, "same method has a different footprint")
    speeds = [float(x["speed"]) for x in rows]
    enough = all(int(x["enough"]) for x in rows)
    stable = [float(x["stable"]) for x in rows] if enough else []
    out = {k: rows[0][k] for k in ("case", "method", "reference")+DATA}
    return dict(**out, studies=len(rows), min_speed=fixed(min(speeds)), max_speed=fixed(max(speeds)),
                median_speed=fixed(median(speeds)), spread=fixed(max(speeds)/min(speeds)),
                flip=int(min(speeds) < 1 < max(speeds)), all_faster=int(min(speeds) > 1),
                all_enough=int(enough), stable_flip=int(min(stable) < 1 < max(stable)) if enough else "NA",
                all_strong=int(all(int(x["strong"]) for x in rows)))


def combine(rows):
    conditions = [x for x in rows if x["all_enough"]]
    return dict(method=rows[0]["method"], reference=rows[0]["reference"], problems=len(rows),
                observations=sum(x["studies"] for x in rows), all_enough=len(conditions),
                all_strong=sum(x["all_strong"] for x in rows), all_faster=sum(x["all_faster"] for x in rows),
                flip=sum(x["flip"] for x in rows), stable_flip=sum(x["stable_flip"] for x in conditions),
                median_spread=fixed(median(float(x["spread"]) for x in rows)),
                worst_spread=fixed(max(float(x["spread"]) for x in rows)))


def render(studies=STUDIES):
    entries = defaultdict(list)
    for mode in studies:
        for key, r in series(mode):
            entries[key].append(r)
    records, summary = [], []
    grouped = defaultdict(list)
    for key, rows in sorted(entries.items()):
        if len(rows) > 1:
            s = summarize(rows)
            grouped[key[:2]].append(s)
            records.extend(rows)
            summary.append(s)
    require(sum(x["studies"] for x in summary) == len(records), "wrong number of repeats")
    if studies == STUDIES:
        require(set(studies) == set(bench.SEEDS)-{"guard", "cursor"} and set(grouped) == set(PAIRS), "missing control")
    return {"paired.csv": cn.csv_text(records), "overlap.csv": cn.csv_text(summary),
            "totals.csv": cn.csv_text([combine(rows) for rows in grouped.values()])}


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--check", action="store_true")
    p.add_argument("--plan", action="store_true", help="only enumerate comparisons from input hashes")
    args = p.parse_args()
    files = {"plan.csv": inventory()}
    if not args.plan:
        files.update(render())
    if not args.check:
        FOLDER.mkdir(parents=True, exist_ok=True)
    for key, text in files.items():
        path = FOLDER/key
        if args.check:
            require(path.read_text() == text, "different repeated controls "+key)
        else:
            path.write_text(text)


if __name__ == "__main__":
    main()
