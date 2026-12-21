"""Independent six-round 1 MiB comparison. Only 'run' uses the device."""
import argparse
from datetime import datetime
import csv
import json
from math import sqrt
import os
from pathlib import Path
from statistics import median
import subprocess
import sys
from tempfile import TemporaryDirectory
import time

from grid_trial import TRIALS, PLAN, prepare, verify
from products import digest
from usb_report import similar_load, load_range


NAMES = tuple(case[0] for case in TRIALS)
# Each position occurs twice for every method; adjacent rounds are reversed.
ORDERS = ((0,1,2), (2,1,0), (1,2,0), (0,2,1), (2,0,1), (1,0,2))
HEADER = ("layout", "base", "requests", "payload_bytes", "peak_bytes", "returned_bytes",
          "rounds", "retries", "layout_ms", "prepare_ms", "device_ms", "transfer_compute_ms",
          "total_ms", "min_ratio", "paired_ratio", "max_ratio", "balanced_ratio",
          "similar_load_pairs", "similar_load_ratio", "device_ratio", "output_sha256")


def trial(client, generator):
    commands, plans = prepare(client, generator)
    if plans != json.loads(PLAN.read_text()):
        raise ValueError("plan changed; USB has not been opened")
    with TemporaryDirectory(dir="build") as work:
        for i, order in enumerate(ORDERS):
            for j, idx in enumerate(order):
                file = Path(work)/f"{i}-{j}.f32"
                cmd = [*commands[idx], "-out", file, "-verify", "mul"]
                print(i, j, NAMES[idx], file=sys.stderr, flush=True)
                before = os.getloadavg()[0]
                start = time.perf_counter_ns()
                proc = subprocess.run(cmd, capture_output=True, text=True)
                dt = time.perf_counter_ns()-start
                after = os.getloadavg()[0]
                print(proc.stderr, end="", file=sys.stderr, flush=True)
                proc.check_returncode()
                rec = json.loads(proc.stdout)
                if digest(file) != rec["output_sha256"]:
                    raise ValueError("on-disk output changed")
                rec.update(round=i, order=j, name=NAMES[idx], process_ns=dt,
                           load1_before=before, load1_after=after,
                           retries=proc.stderr.count("retry after serial timeout"))
                print(json.dumps(rec), flush=True)
                yield rec


def analyze(records):
    by = {}
    previous = None
    schedule = [(i,j,NAMES[idx]) for i,order in enumerate(ORDERS) for j,idx in enumerate(order)]
    for rec, key in zip(records, schedule, strict=True):
        i, j, name = key
        if (rec["round"],rec["order"],rec["name"]) != key or rec["retries"] < 0:
            raise ValueError("wrong order or retry count")
        load_range(rec)
        for part in rec["tiles"]:
            t = datetime.fromisoformat(part["utc"].replace("Z", "+00:00"))
            if t.tzinfo is None or previous and t <= previous:
                raise ValueError("invalid chronology")
            previous = t
            stages = [part[k+"_ns"] for k in ("upload", "command", "download")]
            if (min(stages) <= 0 or sum(stages) > part["transfer_compute_ns"]
                    or part["device_us"]*1000 > part["command_ns"]):
                raise ValueError("invalid USB times")
        total = rec["prepare_ns"]+rec["transfer_compute_ns"]+rec.get("layout_ns",0)
        if not 0 < total <= rec["process_ns"]:
            raise ValueError("inconsistent total time")
        by[i,name] = dict(rec, total_ns=total)
    plan = json.loads(PLAN.read_text())
    for i in range(6):
        verified = verify([by[i,n] for n in NAMES], plan)
        if len({v["returned"] for v in verified}) != 1:
            raise ValueError("output payload changes with partition")
    for name, base in (("raw","raw"), ("fixed","raw"), ("encoded","raw"), ("encoded","fixed")):
        rows = [by[i,name] for i in range(6)]
        pairs = [(by[i,base], rows[i]) for i in range(6)]
        ratios = [a["total_ns"]/b["total_ns"] for a,b in pairs]
        balanced = [sqrt(ratios[i]*ratios[i+1]) for i in (0,2,4)]
        similar = [x for (a,b),x in zip(pairs,ratios) if similar_load(a,b)]
        def ms(key, unit=1e6):
            return f"{median(r.get(key,0) for r in rows)/unit:.6f}"
        first = rows[0]
        yield (name, base, len(first["tiles"]), first["encoded_bytes"],
               first["max_request_plus_product_bytes"], first["returned_bytes"],
               6, sum(r["retries"] for r in rows), ms("layout_ns"), ms("prepare_ns"),
               ms("device_us",1000), ms("transfer_compute_ns"), ms("total_ns"),
               *(f"{v:.6f}" for v in (min(ratios),median(ratios),max(ratios),median(balanced))),
               len(similar), f"{median(similar):.6f}" if similar else "",
               f"{median(a['device_us']/b['device_us'] for a,b in pairs):.6f}",
               first["output_sha256"])


if __name__ == "__main__":
    p=argparse.ArgumentParser(description=__doc__)
    p.add_argument("op", choices=("run", "audit"))
    p.add_argument("--client", default="build/fmctl")
    p.add_argument("--generator", default="build/fmfiles")
    p.add_argument("--record", type=Path, default=Path("results/pi-v27-grid-repeat.jsonl"))
    args=p.parse_args()
    if args.op == "run":
        list(analyze(trial(args.client,args.generator)))
        print("PASS all 18 products and every permutation",file=sys.stderr)
    else:
        data = [json.loads(row) for row in args.record.read_text().splitlines()]
        w=csv.writer(sys.stdout, lineterminator="\n")
        w.writerow(HEADER)
        w.writerows(analyze(data))
