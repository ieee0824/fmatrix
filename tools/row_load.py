"""Separate failed CPU-time checks and reference-probe checks for every window."""
import argparse
from collections import defaultdict
import csv
from datetime import datetime, timedelta
import gzip
from itertools import islice
from statistics import median

from armprobe.report import require
from chain_native import csv_text
from chain_native_report import admissible
import row_order
from single import probes

FOLDER = row_order.REPORT.parent/"chain-row-shared-native"
LOCATIONS = (FOLDER, FOLDER/"repeat", FOLDER/"replication", FOLDER/"replication"/"repeat")


def by_window(run, folder):
    with gzip.open(folder/"raw.csv.gz", "rt", newline="") as stream:
        data = csv.DictReader(stream)
        for w in range(4):
            rows = list(islice(data, 10800))
            require(len(rows) == 10800 and all(int(r["window"]) == w for r in rows),
                    "expected four complete shared windows")
            pairs = defaultdict(list)
            pre = []
            for r in rows:
                if r["method"] in ("tuned", "balanced"):
                    pairs[r["case"], r["pair"]].append(r)
                pre.append(probes(r)[0])
            require(len(pairs) == 540, "incomplete primary comparison")
            passed = clock = spread = both = 0
            for group in pairs.values():
                require(len(group) == 4 and len({(r["method"], r["pass"]) for r in group}) == 4,
                        "primary group mismatch")
                cpu_bad = any(20*abs(int(r[k])-int(r["wall_ns"])) > int(r["wall_ns"])
                              for r in group for k in ("cpu_ns", "thread_ns"))
                require(len({r["probe_reps"] for r in group}) == 1, "changed reference size")
                probe = [int(r[k]) for r in group for k in ("pre_ns", "post_ns")]
                probe_bad = 10*max(probe) > 11*min(probe)
                ok = not cpu_bad and not probe_bad
                require(ok == admissible(group, 5, 10), "screen disagreement")
                passed += ok
                clock += cpu_bad
                spread += probe_bad
                both += cpu_bad and probe_bad
            require(passed+clock+spread-both == 540, "incomplete failure reasons")
            end = datetime.fromisoformat(rows[-1]["start"])+timedelta(
                microseconds=1+(int(rows[-1]["wall_ns"])+999)//1000)
            yield dict(run=run, window=w, first_start=rows[0]["start"], end_upper=end.isoformat(),
                       batches=len(rows), pre_ns_per_probe=f"{median(pre):.3f}",
                       pairs=len(pairs), cpu_fail=clock, spread_fail=spread, both_fail=both,
                       passed=passed)
        require(next(data, None) is None, "unexpected timing row")


def render():
    records, prev = [], None
    for run, folder in enumerate(LOCATIONS, 1):
        for file in ("program.sha256", "plan.csv"):
            require((folder/file).read_bytes() == (FOLDER/file).read_bytes(), "changed "+file)
        rows = list(by_window(run, folder))
        for r in rows:
            require(prev is None or datetime.fromisoformat(r["first_start"]) > prev,
                    "overlapping windows or runs")
            prev = datetime.fromisoformat(r["end_upper"])
        with (folder/"comparisons.csv").open() as stream:
            total = sum(int(r["passed"]) for r in csv.DictReader(stream)
                        if r["method"] == "balanced" and r["reference"] == "tuned")
        require(total == sum(r["passed"] for r in rows), "different primary support")
        records.extend(rows)
    return csv_text(records)


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--check", action="store_true")
    args = p.parse_args()
    text = render()
    path = FOLDER/"load.csv"
    if args.check:
        require(path.read_text() == text, "changed load summary")
    else:
        path.write_text(text)
    print("checked 16 windows in four separate shared-slot runs")


if __name__ == "__main__":
    main()
