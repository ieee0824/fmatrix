"""Check the time intervals of the archived batches without rejecting slow samples."""
import argparse
from collections import Counter
import csv
from datetime import datetime, timedelta
import gzip
import hashlib
from pathlib import Path
import re

from armprobe.report import require
from chain_native import csv_text
import contest_common as cm
import contest_native as bench


OUT = cm.RESULTS/"chain-timing-windows.csv"
REPLAY = "rebase-repeat"


def summarize(study, rows, count, previous_end=None):
    first = last = None
    windows = Counter()
    cpu = thread = probe = any_flag = 0
    for r in rows:
        require(r["mode"] == bench.program_mode(study.removesuffix("-repeat")), "unexpected timing method")
        windows[int(r["window"])] += 1
        now = datetime.fromisoformat(r["start"])
        require(now.tzinfo is not None and now.utcoffset() == timedelta(0), "not UTC")
        wall, proc, task, pre, post = (int(r[k]) for k in
            ("wall_ns", "cpu_ns", "thread_ns", "pre_ns", "post_ns"))
        require(min(wall, proc, task, pre, post) > 0, "nonpositive timing")
        # Only the measured batch itself. Date parsing truncates to microseconds.
        require(previous_end is None or now >= previous_end, "overlapping batch times")
        previous_end = now+timedelta(microseconds=wall//1000)
        first = first or r["start"]
        last = r["start"]
        a = abs(proc-wall)*20 > wall
        b = abs(task-wall)*20 > wall
        c = 10*max(pre, post) > 11*min(pre, post)
        cpu += a
        thread += b
        probe += c
        any_flag += a or b or c
    require(windows.total() == count and all(windows[i]*bench.WINDOWS == count > 0
                                             for i in range(bench.WINDOWS)), "batch count")
    return dict(study=study, batches=count, first_start=first, last_start=last,
                cpu_outside_5=cpu, thread_outside_5=thread, probe_over_110=probe,
                any_flag=any_flag), previous_end


def program(folder, study, binaries=None):
    base = "scan" if study in ("scans", "rebase", REPLAY) else study
    name = base+"-pinned"
    value = (folder/"program.sha256").read_text()
    require(re.fullmatch(r"[a-f0-9]{64}  "+re.escape(name)+r"\n", value), "invalid program record")
    if binaries is not None:
        require(hashlib.sha256((binaries/name).read_bytes()).hexdigest() == value[:64],
                "different program "+name)
    return value[:64]


def check_rejected(folder):
    """Reproduce the failure in the excluded first run. Never repair or pool it."""
    rejected = folder/"rejected-clock"
    for item in ("program.sha256", "plan.csv"):
        require((folder/item).read_bytes() == (rejected/item).read_bytes(),
                "raw retry changed executable or plan")
    path = rejected/"raw.csv.gz"
    require(hashlib.sha256(path.read_bytes()).hexdigest() ==
            "56293338013a5acf744c9950f698c22ac03cc8a401a51ad8d64a53f2e7042489",
            "changed rejected raw study")
    with gzip.open(path, "rt", newline="") as f:
        try:
            summarize("raw", csv.DictReader(f), 105600)
        except ValueError as error:
            if str(error) != "overlapping batch times":
                raise
        else:
            raise ValueError("expected the rejected clock overlap")
    previous = end = None
    overlaps = []
    count = 0
    with gzip.open(path, "rt", newline="") as f:
        for count, row in enumerate(csv.DictReader(f), 1):
            when = datetime.fromisoformat(row["start"])
            if end is not None and when < end:
                overlaps.append((count, previous, row["start"]))
            previous = row["start"]
            end = when+timedelta(microseconds=int(row["wall_ns"])//1000)
    require(count == 105600 and overlaps == [
        (51893, "2026-12-25T13:51:21.221119Z", "2026-12-25T13:51:21.178633Z")
    ], "unexpected rejected clock intervals")


def render(studies, binaries=None):
    with (cm.RESULTS/"chain-study-counts.csv").open() as f:
        counts = {r["study"]: int(r["batches"]) for r in csv.DictReader(f)}
    counts[REPLAY] = counts["rebase"]
    records = []
    previous = scan = None
    for study in studies:
        folder = cm.RESULTS/("chain-"+study.removesuffix("-repeat")+"-native")
        if study == REPLAY:
            folder = folder/"repeat"
        digest = program(folder, study, binaries)
        if study == "scans":
            scan = digest
        elif study in ("rebase", REPLAY):
            require(digest == scan, "different scan executable")
        with gzip.open(folder/"raw.csv.gz", "rt", newline="") as f:
            out, previous = summarize(study, csv.DictReader(f), counts[study], previous)
        records.append(out | {"program_sha256": digest})
    return csv_text(records)


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--check", action="store_true")
    p.add_argument("--binaries", type=Path, help="also hash the local M2 executables")
    args = p.parse_args()
    modes = list(bench.SEEDS)
    modes.insert(modes.index("rebase")+1, REPLAY)
    # The first raw study failed the timestamp check. Its complete,
    # same-order retry ran last, after all other studies.
    modes.append(modes.pop(modes.index("raw")))
    check_rejected(cm.RESULTS/"chain-raw-native")
    data = render(modes, args.binaries)
    if args.check:
        require(OUT.read_text() == data, "batch intervals changed")
    else:
        OUT.write_text(data)


if __name__ == "__main__":
    main()
