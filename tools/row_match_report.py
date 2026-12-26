"""Keep two registered pairs separate and check consistency across all four runs."""
import argparse
import csv
import gzip
from pathlib import Path

from armprobe.report import require
import compact_reuse
import row_match
import row_order
import row_repeat
import scan_common
import timing_windows

MODE = "row-match"


def read(folder, file):
    with (folder/file).open() as f:
        return list(csv.DictReader(f))


def replay(root):
    signature = timing_windows.program(root, MODE)
    schedule = (root/"plan.csv").read_bytes()
    previous_end = None
    for pair in (root, root/"replication"):
        for folder in (pair, pair/"repeat"):
            require(timing_windows.program(folder, MODE)==signature and (folder/"plan.csv").read_bytes()==schedule,
                    "different executable or schedule")
            with gzip.open(folder/"raw.csv.gz", "rt", newline="") as f:
                clock, previous_end = timing_windows.summarize(MODE, csv.DictReader(f), 7200, previous_end)
            require([{k:str(v) for k,v in clock.items()}]==read(folder,"clock.csv"), "different clock")
        for file, text in row_repeat.compare(pair, pair/"repeat", MODE).items():
            require((pair/file).read_text()==text, "different report "+file)
        row_order.output(pair/"reuse.csv", compact_reuse.analyze(pair, MODE), True)


def overview(root):
    folders = (root, root/"replication")
    pairs = [read(p,"paired.csv") for p in folders]
    expected = {(name,x,y) for name in row_match.archive() for x,y in row_match.PAIRS}
    for a,b in zip(*pairs,strict=True):
        key = a["case"],a["method"],a["reference"]
        require(key in expected and key==(b["case"],b["method"],b["reference"]), "changed comparisons")
        expected.remove(key)
        both = a["decision"], b["decision"]
        if both[0]==both[1] and both[0] in ("faster","slower"):
            decision = both[0]
        elif "reversal" in both or set(both)=={"faster","slower"}:
            decision = "reversal"
        else:
            decision = "unresolved"
        extra = {}
        for i, r in enumerate((a,b)):
            for j in (1,2):
                for k in ("speed","passed","windows","decision"):
                    extra[k+str(2*i+j)] = r[k+str(j)]
        yield dict(suite=a["suite"],case=key[0],method=key[1],reference=key[2],
                   original=both[0],replication=both[1],all_four=decision,**extra)
    require(not expected,"missing comparisons")


def reuse(root):
    pairs = [read(p,"reuse.csv") for p in (root,root/"replication")]
    for a,b in zip(*pairs,strict=True):
        key = {k:a[k] for k in ("method","case","reference","free")}
        require(all(b[k]==v for k,v in key.items()), "changed reuse inputs")
        all_four = a["result"]==b["result"]=="estimate"
        values = [int(r[k+str(i)]) for r in (a,b) for k in ("first","stable") for i in (1,2)] if all_four else []
        yield dict(**key, original=a["result"],replication=b["result"],
                   first_low=min(values,default=""),first_high=max(values,default=""))


if __name__=="__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--dir",type=Path,default=scan_common.folder(MODE,True))
    parser.add_argument("--check",action="store_true")
    args = parser.parse_args()
    replay(args.dir)
    row_order.output(args.dir/"four-runs.csv",overview(args.dir),args.check)
    row_order.output(args.dir/"four-reuse.csv",reuse(args.dir),args.check)
    print("Verified 28800 batches in four separate sessions")
