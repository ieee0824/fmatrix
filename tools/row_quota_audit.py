"""Rebuild the quota study's native reports and check the chronology of all runs."""
import argparse
from datetime import datetime
import hashlib
from pathlib import Path

from armprobe.report import require
import row_compact
import row_four
import row_order
from row_quota_bound import ROOT
import row_repeat
import scan_common

MODES = ("quota", "series", "locality", "eleven", "pack", "24", "nested", "ten", "adjacent",
         "adj-pack", "adj-short", "adj-long", "adj-gap", "adj-nine", "circle", "circle-pack",
         "circle-series", "circle-ten", "circle-ten-pack", "transfer", "dual", "quartet",
         "quartet-pack", "lookup-pack", "lookup-series", "holdout", "bands", "bands-pack",
         "band-build", "band-fast", "fragments", "fragments-pack", "grid", "part-series", "aligned")
REPLICATED = {"locality", "nested", "quartet", "fragments", "aligned"}
EARLY = frozenset(MODES[:7])


def audit(binaries=None, *, modes=MODES, replicated=REPLICATED):
    records = []
    fingerprints = {}
    for label in modes:
        mode = "row-"+label
        folder = scan_common.folder(mode, True)
        print("checking", mode, flush=True)
        for index in range(1+int(label in replicated)):
            pair = folder if not index else folder/"replication"
            for name, data in row_repeat.compare(pair, pair/"repeat", mode).items():
                require((pair/name).read_text() == data, "different "+mode+"/"+name)
            digest, filename = (pair/"program.sha256").read_text().split()
            require(len(digest) == 64 and int(digest, 16) > 0 and Path(filename).name == filename,
                    "invalid program record")
            if binaries is not None:
                if filename not in fingerprints:
                    fingerprints[filename] = hashlib.sha256((binaries/filename).read_bytes()).hexdigest()
                require(digest == fingerprints[filename], "different binary "+filename)
            load = "NA"
            if label not in EARLY or (label == "nested" and index):
                start, = row_compact.read(pair/"start.csv")
                load = start["load1"]
                require(0 <= float(load) <= 6, mode+": launch guard")
                if label == "aligned" and index:
                    require(float(load) <= 4, mode+": replication launch guard")
            for repeat, dest in enumerate((pair, pair/"repeat")):
                r, = row_compact.read(dest/"clock.csv")
                require(r["study"] == mode, "wrong clock")
                if load != "NA":
                    require(datetime.fromisoformat(start["utc"]) < datetime.fromisoformat(r["first_start"]),
                            mode+": launch time")
                records.append(dict(study=mode, run=1+index*2+repeat, pair_start_load1=load,
                                    **{k: v for k, v in r.items() if k != "study"}, program_sha256=digest))
        if label in replicated:
            details, totals = row_four.audit(folder, mode)
            row_order.output(folder/"four.csv", details, True)
            row_order.output(folder/"four-summary.csv", totals, True)
    records.sort(key=lambda r: datetime.fromisoformat(r["first_start"]))
    for a, b in zip(records, records[1:]):
        require(datetime.fromisoformat(a["last_start"]) < datetime.fromisoformat(b["first_start"]),
                "interleaved native batch starts")
    if binaries is not None:
        print("verified", len(fingerprints), "pinned executables")
    return records


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true")
    parser.add_argument("--binaries", type=Path, help="also verify pinned executables if available")
    args = parser.parse_args()
    rows = audit(args.binaries)
    row_order.output(ROOT/"runs.csv", rows, args.check)
    print(len(rows), "runs,", sum(int(r["batches"]) for r in rows), "batches,",
          sum(int(r["any_flag"]) for r in rows), "flagged")
