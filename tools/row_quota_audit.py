"""Rebuild the quota study's native reports and check the chronology of all runs."""
import argparse
from datetime import datetime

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
         "band-build", "band-fast", "fragments", "fragments-pack", "grid", "part-series")
REPLICATED = {"locality", "nested", "quartet", "fragments"}
EARLY = frozenset(MODES[:7])


def audit():
    records = []
    for label in MODES:
        mode = "row-"+label
        folder = scan_common.folder(mode, True)
        print("checking", mode, flush=True)
        for index in range(1+int(label in REPLICATED)):
            pair = folder if not index else folder/"replication"
            for name, data in row_repeat.compare(pair, pair/"repeat", mode).items():
                require((pair/name).read_text() == data, "different "+mode+"/"+name)
            digest = (pair/"program.sha256").read_text().split()[0]
            require(len(digest) == 64 and int(digest, 16) > 0, "missing program hash")
            load = "NA"
            if label not in EARLY or (label == "nested" and index):
                start, = row_compact.read(pair/"start.csv")
                load = start["load1"]
                require(0 <= float(load) <= 6, mode+": launch guard")
            for repeat, dest in enumerate((pair, pair/"repeat")):
                r, = row_compact.read(dest/"clock.csv")
                require(r["study"] == mode, "wrong clock")
                if load != "NA":
                    require(datetime.fromisoformat(start["utc"]) < datetime.fromisoformat(r["first_start"]),
                            mode+": launch time")
                records.append(dict(study=mode, run=1+index*2+repeat, pair_start_load1=load,
                                    **{k: v for k, v in r.items() if k != "study"}, program_sha256=digest))
        if label in REPLICATED:
            details, totals = row_four.audit(folder, mode)
            row_order.output(folder/"four.csv", details, True)
            row_order.output(folder/"four-summary.csv", totals, True)
    records.sort(key=lambda r: datetime.fromisoformat(r["first_start"]))
    for a, b in zip(records, records[1:]):
        require(datetime.fromisoformat(a["last_start"]) < datetime.fromisoformat(b["first_start"]),
                "interleaved native batch starts")
    return records


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true")
    args = parser.parse_args()
    rows = audit()
    row_order.output(ROOT/"runs.csv", rows, args.check)
    print(len(rows), "runs,", sum(int(r["batches"]) for r in rows), "batches,",
          sum(int(r["any_flag"]) for r in rows), "flagged")
