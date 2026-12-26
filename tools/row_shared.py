"""Materialize the exact order streams used in the shared-address native comparison."""
import argparse
import csv
import gzip
import json
from pathlib import Path
import struct

from armprobe.report import require
import row_order as bench
import row_compromise as balanced

ARCHIVE = bench.REPORT/"shared-plans.jsonl.gz"
FOLDER = bench.BUILD/"row-shared-plans"
ORDERS = ("natural", "tuned", "balanced", "min-a32")
NAMES = ("span",)+ORDERS


def extract(frame, slot, stats):
    m, = struct.unpack_from("<I", frame, 4)
    at = len(frame)-((8*m+31) & ~31)+4*slot*m
    stream = struct.unpack_from(f"<{m}I", frame, at)
    reads, starts, size, cost = stats
    return dict(Steps=stream, Reads=reads, Starts=starts, Bytes=size, Cost=cost)


def generate(controls):
    sources = (bench.prepare(first_slot="natural"), bench.prepare(first_slot="tuned"), balanced.prepare())
    for natural, tuned, chosen in zip(*sources, strict=True):
        name = chosen[0]["case"]
        require(name == natural[0]["case"] == tuned[0]["case"], "inconsistent inputs")
        plans = [extract(rec[1], 0, rec[2]["fixed"]) for rec in (natural, tuned, chosen)]
        plans.append(extract(chosen[1], 1, chosen[2]["free"]))
        yield json.dumps(dict(Name=name, Inputs=controls[name]["inputs"], Plans=plans),
                         separators=(",", ":"))+"\n"


def unpack(controls, data=None):
    if data is None:
        data = gzip.decompress(ARCHIVE.read_bytes()).decode()
    FOLDER.mkdir(exist_ok=True, parents=True)
    identical, seen = 0, set()
    for line in data.splitlines():
        x = json.loads(line)
        name = x["Name"]
        require(name in controls and name not in seen and x["Inputs"] == controls[name]["inputs"],
                "stale plan")
        m = int(controls[name]["m"])
        seen.add(name)
        require(len(x["Plans"]) == len(ORDERS), "missing native method")
        for p in x["Plans"]:
            require(len(p["Steps"]) == m and sorted(k & 65535 for k in p["Steps"]) == list(range(m))
                    and 65536 <= p["Steps"][0] < 131072 and all(0 <= k < 131072 for k in p["Steps"]),
                    "invalid schedule")
        identical += x["Plans"][0] == x["Plans"][1]
        (FOLDER/(name+".json")).write_text(line+"\n")
    require(seen == set(controls) and identical == 77, "incomplete controls")


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--check", action="store_true")
    args = p.parse_args()
    with (bench.REPORT.parent/"chain-scans"/"controls.csv").open() as stream:
        controls = {r["case"]: r for r in csv.DictReader(stream)}
    text = "".join(generate(controls))
    unpack(controls, text)
    if args.check:
        require(gzip.decompress(ARCHIVE.read_bytes()).decode() == text, "different plans")
    else:
        ARCHIVE.write_bytes(gzip.compress(text.encode(), mtime=0))
    print("verified", len(controls), "sets of plans")


if __name__ == "__main__":
    main()
