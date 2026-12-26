"""Rebuild paired wall and thread estimates from all samples, including disturbed batches."""
import argparse
from collections import defaultdict
import csv
from datetime import datetime
import gzip
from itertools import islice
from pathlib import Path
from statistics import median

from armprobe.report import require
import chain_native as cn
import chain_native_report as report
import chain_sensitivity as sensitivity
import contest_common as cm
import contest_native as bench
import single
import scan_common as sc
import raw_common as rc


def check_block(rows, job, names, prev, plans):
    probes = rows[0]["probe_reps"]
    for i, r in enumerate(rows):
        require(int(r.pop("window")) == job["window"], "window order")
        where, pos = divmod(i, len(names))
        require((int(r["pair"]), int(r["pass"]), int(r["position"])) ==
                (*divmod(where, 2), pos), "pass order")
        now = datetime.fromisoformat(r["start"])
        require(now.tzinfo is not None and (prev is None or now > prev), "clock order")
        prev = now
        require(r["probe_reps"] == probes and int(r["cpu_ns"]) > 0 and int(r["thread_ns"]) > 0,
                "counter or probe missing")
        size = int(r["left_B"]), int(r["work_B"])
        empty = r["mode"] in bench.DIRECT and job["case"] == "raw-empty" and r["method"] in rc.BLANK
        require((size[0] > 0 or empty and size[0] == 0) and size[1] >= 0 and
                plans.setdefault(r["method"], size) == size,
                "inconsistent storage")
    return prev


def load(folder, refs, mode="contest", check_sizes=True):
    names = bench.names(mode)
    jobs = bench.schedule(refs, mode)
    require((folder/"plan.csv").read_text() == cn.csv_text(jobs), "changed schedule")
    require(bench.PAIRS == cn.PAIRS and bench.WINDOWS == cn.WINDOWS, "wrong sample design")
    cases, plans = defaultdict(list), defaultdict(dict)
    prev = None
    size = 2*bench.PAIRS*len(names)
    with gzip.open(folder/"raw.csv.gz", "rt", newline="") as stream:
        reader = csv.DictReader(stream)
        require(reader.fieldnames == ["window"]+bench.HEADER, "columns")
        for job in jobs:
            name = job["case"]
            rows = list(islice(reader, size))
            require(len(rows) == size and len(cases[name]) == job["window"], "incomplete block")
            prev = check_block(rows, job, names, prev, plans[name])
            block = bench.validate(job, rows, refs[name], mode=mode)
            # The join keys have already been checked. Discard duplicates
            # in memory only, retaining the complete archived raw data.
            for r in rows:
                for k in ("inputs", "answer", "start", "order_seed", "goarch", "case"):
                    del r[k]
            cases[name].append(block)
        require(next(reader, None) is None, "extra sample")
    require(cases.keys() == refs.keys() and all(len(v) == cn.WINDOWS for v in cases.values()),
            "missing windows")
    if check_sizes:
        bench.check_plans(mode, refs, plans)
    return cases


def individual(cases, refs, names):
    for case, blocks in sorted(cases.items()):
        for method in names:
            r = blocks[0][0, 0][method]
            a, b = (int(r[k]) for k in ("left_B", "work_B"))
            windows = [[single.pair_time(block, i, method) for i in range(cn.PAIRS)]
                       for block in blocks]
            centers = [median(w) for w in windows]
            yield dict(suite=refs[case]["suite"], case=case, method=method, left_B=a,
                       work_B=b, total_B=a+b, time_ns=f"{median(sum(windows, [])):.3f}",
                       min_window_ns=f"{min(centers):.3f}", max_window_ns=f"{max(centers):.3f}")


def compare(blocks, method, ref):
    decide = blocks[0][0, 0][method]["mode"] in ("row-order", "row-shared", "row-public", "row-groups", "row-compact", "row-spread", "row-match", "row-quota", "row-series")
    row = report.measure(blocks, method, ref, include_thread=True, decide=decide)
    del row["groups"]
    a, b = (sum(int(row[p+k]) for k in ("left_B", "work_B")) for p in ("", "ref_"))
    row.update(total_B=a, ref_total_B=b, total_ratio=cm.median_ratio([(a, b)]))
    return row


def combine(rows):
    out = report.aggregate(rows, include_thread=True)
    if "decision" in rows[0]:
        for key in ("faster", "slower", "inconclusive", "insufficient"):
            out[key] = sum(r["decision"] == key for r in rows)
    out.update(total_wins=sum(r["total_B"] < r["ref_total_B"] for r in rows),
               left_wins=sum(int(r["left_B"]) < int(r["ref_left_B"]) for r in rows),
               total_ratio=cm.median_ratio((r["total_B"], r["ref_total_B"]) for r in rows),
               left_ratio=cm.median_ratio((int(r["left_B"]), int(r["ref_left_B"])) for r in rows),
               both_wins=sum(float(r["speed"]) > 1 and r["total_B"] < r["ref_total_B"] for r in rows))
    return out


def summarize(cases, refs, names, pairs, cohort=cm.cohort):
    timings = list(individual(cases, refs, names))
    details, totals, stability = [], [], []
    groups = defaultdict(list)
    for name in sorted(cases):
        suite = refs[name]["suite"]
        for family in sorted({suite, cohort(suite)}):
            groups[family].append(name)
    for method, ref in pairs:
        prices, probes = {}, {}
        for case in sorted(cases):
            blocks = cases[case]
            r = compare(blocks, method, ref)
            prices[case] = r
            details.append(dict(suite=refs[case]["suite"], case=case, **r))
            estimates = [sensitivity.one_window(w, method, ref) for w in blocks]
            probes[case] = tuple(zip(*estimates))
        for group, keys in sorted(groups.items()):
            totals.append(dict(suite=group, method=method, reference=ref,
                               **combine([prices[k] for k in keys])))
            if len(keys) > 1:
                stability.append(sensitivity.row(group, method, ref, [probes[k] for k in keys]))
    return {k+".csv": cn.csv_text(rows) for k, rows in
            (("timings", timings), ("comparisons", details), ("totals", totals), ("sensitivity", stability))}


def render(folder, mode="contest"):
    refs = bench.archive(mode)
    pairs = bench.comparisons(mode)
    report_files = {}
    if mode in ("row-order", "row-shared", "row-public", "row-groups", "row-compact", "row-spread", "row-match", "row-quota", "row-series"):
        from timing_windows import summarize as check_times
        count = 2*bench.WINDOWS*bench.PAIRS*len(refs)*len(bench.names(mode))
        with gzip.open(folder/"raw.csv.gz", "rt", newline="") as f:
            row, _ = check_times(mode, csv.DictReader(f), count)
        report_files["clock.csv"] = cn.csv_text([row])
    cohort = {"row-public": lambda _: "all24", "row-groups": lambda _: "all15", "row-compact": lambda _: "all19", "row-spread": lambda _: "all19", "row-match": lambda _: "all15", "row-quota": lambda _: "all15", "row-series": lambda _: "all2"}.get(mode, sc.cohort)
    report_files.update(summarize(load(folder, refs, mode), refs, bench.names(mode), pairs, cohort))
    return report_files


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--dir", type=Path)
    p.add_argument("--mode", choices=bench.TIMED_SEEDS, default="contest")
    p.add_argument("--check", action="store_true")
    args = p.parse_args()
    folder = args.dir or sc.folder(args.mode, True)
    for key, text in render(folder, args.mode).items():
        path = folder/key
        if args.check:
            require(path.read_text() == text, "differs: "+str(path))
        else:
            path.write_text(text)


if __name__ == "__main__":
    main()
