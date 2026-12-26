"""Recreate all native reports from raw batches and check every pinned executable within each experiment."""
import argparse
from pathlib import Path

from armprobe.report import require
import row_intervals
import row_order
from row_quota_audit import audit

GROUPS = {"intervals": ("intervals", "interval-grid", "interval-pack"),
          "shapes": ("shapes", "shape-grid", "shape-pack"),
          "triples": ("triples", "triple-pack", "triple-parts", "triple-grid"),
          "windows": ("windows", "window-pack")}


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true")
    parser.add_argument("--binaries", type=Path)
    args = parser.parse_args()
    modes = [label for group in GROUPS.values() for label in group]
    rows = audit(args.binaries, modes=modes, replicated={"intervals", "windows"})
    for name, labels in GROUPS.items():
        studies = {"row-"+k for k in labels}
        require(len({r["program_sha256"] for r in rows if r["study"] in studies}) == 1, name+": executable changed")
    row_order.output(row_intervals.ROOT.parent/"exploration-clocks.csv", rows, args.check)
    print("Audited", len(rows), "runs,", sum(int(r["batches"]) for r in rows), "batches,",
          sum(int(r["any_flag"]) for r in rows), "flagged")
