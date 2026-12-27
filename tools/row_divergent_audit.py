"""Recreate all native reports from raw batches and check every pinned executable within each experiment."""
import argparse
from pathlib import Path

from armprobe.report import require
import row_intervals
import row_compact
import row_order
from row_quota_audit import audit
import scan_common

GROUPS = {"intervals": ("intervals", "interval-grid", "interval-pack"),
          "shapes": ("shapes", "shape-grid", "shape-pack"),
          "triples": ("triples", "triple-pack", "triple-parts", "triple-grid"),
          "windows": ("windows", "window-pack"),
          "rivals": ("rivals", "rival-pack"),
          "split": ("split", "split-pack"),
          "offsets": ("offsets", "offset-pack"),
          "used": ("used", "used-pack"),
          "fresh": ("fresh", "fresh-pack"),
          "phases": ("phases", "phase-pack"),
          "union": ("union", "union-pack"),
          "few": ("few", "few-pack"),
          "pivot": ("pivot", "pivot-pack"),
          "bitstream": ("bitstream", "bitstream-pack"),
          "gpr": ("gpr",),
          "wrap": ("wrap",),
          "rounded": ("rounded", "rounded-pack"),
          "projection": ("projection", "projection-pack"),
          "holes": ("holes", "holes-pack"),
          "verified": ("verified", "verified-pack"),
          "compactcut-pack": ("compactcut-pack",),
          "listcut-pack": ("listcut-pack",),
          "radix": ("radix", "radix-pack"),
          "ragged": ("ragged", "ragged-pack"),
          "tail": ("tail", "tail-pack"),
          "biaxis": ("biaxis", "biaxis-pack"),
          "biguard-pack": ("biguard-pack",),
          "streams": ("streams","streams-pack"),
          "colex": ("colex","colex-pack"),
          "mirror": ("mirror","mirror-pack"),
          "shelf": ("shelf","shelf-pack"),
          "overlay": ("overlay","overlay-pack"),
          "translate": ("translate","translate-pack"),
          "priced": ("priced","priced-pack"),
          "fence": ("fence","fence-pack"),
          "paint": ("paint","paint-pack"),
          "routes": ("routes","routes-pack"),
          "partial": ("partial","partial-pack"),
          "inside": ("inside", "inside-pack"),
          "fold-pack": ("fold-pack",),
          "axis": ("axis", "axis-pack"),
          "digits": ("digits", "digits-pack"),
          "cartesian": ("cartesian", "cartesian-pack"),
          "livecut": ("livecut", "livecut-pack"),
          "recut": ("recut", "recut-pack"),
          "coltree": ("coltree", "coltree-pack"),
          "blockfix": ("blockfix", "blockfix-pack"),
          "suffix": ("suffix", "suffix-pack"),
          "code16": ("code16", "code16-pack"),
          "joint": ("joint", "joint-pack"),
          "lineage": ("lineage", "lineage-pack"),
          "states": ("states", "states-pack"),
          "spans": ("spans", "spans-pack"),
          "mobility": ("mobility", "mobility-pack"),
          "emit": ("emit", "emit-pack"),
          "residue": ("residue", "residue-pack"),
          "join": ("join", "join-pack"),
          "repair": ("repair", "repair-pack"),
          "width": ("width", "width-pack")}

# The first hardware checkpoint closes with biaxis. Keep the list fixed:
# an absent log for a committed study must fail the audit, never shrink it.
AFTER_BIAXIS = {"biguard-pack", "streams", "colex", "mirror", "shelf", "overlay",
                "translate", "priced", "fence", "paint", "routes", "partial"}


def needs_replication(label):
    # Registered decision before inspecting timings, including the
    # "at least" case. The builder studies time only construction, so
    # each prespecified replication gate applies to the pack study itself.
    folder = scan_common.folder("row-"+label, True)
    rows = []
    for directory in (folder, folder/"repeat"):
        clock, = row_compact.read(directory/"clock.csv")
        rows.append(100*int(clock["any_flag"]) >= 15*int(clock["batches"]))
    require(any(rows) == (folder/"replication").exists(), label+": replication rule")
    return any(rows)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true")
    parser.add_argument("--binaries", type=Path)
    parser.add_argument("--all", action="store_true", help="also require the twelve follow-up groups")
    args = parser.parse_args()
    groups = {k:v for k,v in GROUPS.items() if args.all or k not in AFTER_BIAXIS}
    modes = [label for group in groups.values() for label in group]
    extra = {g for g in groups if g not in ("intervals", "windows", "shapes", "triples") and needs_replication(g)}
    # Supplementary conversion-only checks added after the host load
    # increased during blockfix-pack (see 2026-12-27-setup-load.md).
    for label in ("blockfix", "coltree", "recut", "livecut", "cartesian", "digits", "axis", "radix", "ragged", "tail", "inside", "biaxis", "streams", "colex", "mirror", "shelf", "overlay", "translate", "priced", "fence", "partial", "routes", "paint"):
        if label in groups and needs_replication(label+"-pack"):
            extra.add(label+"-pack")
    rows = audit(args.binaries, modes=modes, replicated={"intervals", "windows"} | extra)
    for name, labels in groups.items():
        studies = {"row-"+k for k in labels}
        require(len({r["program_sha256"] for r in rows if r["study"] in studies}) == 1, name+": executable changed")
    # Keep both rosters reproducible. The expanded run cannot replace the
    # frozen 192-run clock table that scripts and the first report verify.
    report = "exploration-clocks-all.csv" if args.all else "exploration-clocks.csv"
    row_order.output(row_intervals.ROOT.parent/report, rows, args.check)
    print("Audited", len(rows), "runs,", sum(int(r["batches"]) for r in rows), "batches,",
          sum(int(r["any_flag"]) for r in rows), "flagged")
