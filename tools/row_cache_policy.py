"""Replay every ARM access under read allocation, RR and random victims."""
import argparse
from array import array
import csv
import gzip
import io
from statistics import median
import subprocess
import sys

from armprobe import probe
from armprobe.report import require
from chain_native import csv_text
import row_compact
import row_compact_arm
import row_locality_arm as local
import row_match
import row_order

ROOT = local.FOLDER/"policy"
COUNTERS = ROOT/"armv6.csv"
RAW = ROOT/"replay.csv.gz"
NAMES = ("quota6", "local6", "eleven", "direct16", "quota5")
MODES = {"write-lru": 1, "read-lru": 1, "round-victim": 4, "round-fill": 4, "random": 8}
METRICS = ("read", "write", "work")


def shape(method, items):
    m = int(items[1]["m"])
    left = {"quota6": 12*m, "local6": 12*m, "eleven": 11*m+1320, "direct16": 16*m, "quota5": 12*m}
    return left[method], {"direct16": 0, "quota5": 8856}.get(method, 12600), 0, 0, 0


def boot(out, markers, jobs, method, reverse):
    path = out/(method+("-rev" if reverse else "")+".access")
    rows = row_compact_arm.evaluate(out, markers, jobs, reverse, names=(method,), layout=shape,
                                    fixtures=row_match.FIXTURES, variant=NAMES.index(method), lines=path,
                                    every_access=True)
    with path.open("rb") as f:
        data = array("I")
        data.fromfile(f, path.stat().st_size//4)
    if sys.byteorder != "little":
        data.byteswap()
    pos, sentinel = 0, 0xffffffff
    blocks = {}
    for key in [None]*3+list(rows):
        end = data.index(sentinel, pos)
        if key and key[1] == "full":
            r = rows[key]
            chunk = data[pos:end]
            require(len(chunk) >= r["loads"]+r["stores"], "missing individual accesses")
            blocks[key[0]] = chunk
        pos = end+1
    require(pos == len(data), "interval order")
    return rows, blocks


def measure(jobs):
    out, markers = probe.build(policy=True)
    exe = out/"readcache"
    subprocess.run(["go", "build", "-o", exe, "./cmd/readcache"], cwd=probe.ROOT, check=True)
    counts, full, samples = {}, {}, []
    for method in NAMES:
        rows, blocks = boot(out, markers, jobs, method, False)
        require((rows, blocks) == boot(out, markers, jobs, method, True), "unstable counts or addresses")
        counts.update(rows)
        full[method] = blocks
    for name in jobs:
        def fixed(m):
            return array("I", (x for x in full[m][name] if (x & 0x7fffffff) < 0x06000000//32
                               or 0x0c000000//32 <= (x & 0x7fffffff) < 0x0e000000//32))
        require(fixed("quota6") == fixed("local6"), "not the same addresses")
        # The two plans select exactly the same six pairs per row.
        def pair_loads(m):
            return array("I", (x for x in full[m][name] if 0x0e000000//32 <= x < 0x10000000//32))
        require(pair_loads("local6") == pair_loads("eleven"), "pair stream changed")
    for method in NAMES:
        stream = array("I")
        for name in jobs:
            stream.extend(full[method][name])
            stream.append(0xffffffff)
        if sys.byteorder != "little":
            stream.byteswap()
        output = subprocess.check_output([exe], input=stream.tobytes()).decode()
        for line in csv.reader(io.StringIO(output)):
            i, policy, seed, shift, *stats = line
            samples.append(dict(case=list(jobs)[int(i)], method=method, policy=policy,
                                seed=seed, shift=shift, **dict(zip(METRICS, stats, strict=True))))
        print("replayed", method, flush=True)
    return counts, samples


def reports(jobs, counts, rows):
    require(len(counts) == 2*len(jobs)*len(NAMES), "ARM roster")
    require(len(rows) == len(jobs)*len(NAMES)*sum(MODES.values())*128, "replay roster")
    data = {(r["case"], r["method"], r["policy"], int(r["seed"]), int(r["shift"])):
            tuple(int(r[k]) for k in METRICS) for r in rows}
    require(len(data) == len(rows), "duplicate replay")
    summary, differences = [], []
    for name, items in jobs.items():
        m = int(items[1]["m"])
        for method in NAMES:
            r = counts[name, "full", method]
            prep = counts[name, "setup", method]
            left, work = shape(method, items)[:2]
            require(int(prep["allocated_B"]) >= left and int(r["allocated_B"]) == 0, "wrong allocation")
            require(tuple(int(r[k]) for k in ("left_B", "work_B", "dst_read_B", "dst_write_B",
                                                "work_read_B")) == (left, work, 0, 16*m,
                                                {"direct16": 0, "quota5": 40}.get(method, 48)*m), "shape")
            require(data[name, method, "write-lru", 0, 0] ==
                    tuple(int(r[k]) for k in ("l1_rmiss", "l1_wmiss", "work_rmiss")), "plugin replay")
        for k in ("insns", "loads", "stores", "read_B", "write_B", "stack_read_B", "stack_write_B"):
            require(counts[name, "full", "local6"][k] == counts[name, "full", "quota6"][k], "changed loop")
        for policy, seeds in MODES.items():
            observed = {}
            for method in NAMES:
                values = [data[name, method, policy, seed, shift] for seed in range(seeds) for shift in range(128)]
                observed[method] = values
                row = dict(case=name, m=m, method=method, policy=policy, scenarios=len(values))
                for field, a in zip(METRICS, zip(*values), strict=True):
                    row.update({field+"_min": min(a), field+"_med": median(a), field+"_max": max(a)})
                summary.append(row)
            for method, ref in (("local6", "quota6"), ("eleven", "local6"), ("local6", "direct16"),
                                ("quota5", "direct16")):
                row = dict(case=name, m=m, method=method, reference=ref, policy=policy, scenarios=seeds*128)
                for j, k in enumerate(METRICS):
                    d = [a[j]-b[j] for a, b in zip(observed[ref], observed[method], strict=True)]
                    row.update({k+"_min": min(d), k+"_med": median(d), k+"_max": max(d),
                                k+"_wins": sum(x > 0 for x in d), k+"_losses": sum(x < 0 for x in d)})
                differences.append(row)
    return summary, differences


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--offline", action="store_true")
    ap.add_argument("--check", action="store_true")
    args = ap.parse_args()
    jobs = local.cases(not args.offline)
    if args.offline:
        records = row_compact.read(COUNTERS)
        counts = {(r["case"], r["phase"], r["method"]): r for r in records}
        require(len(records) == len(counts), "duplicate ARM record")
        with gzip.open(RAW, "rt", newline="") as f:
            samples = list(csv.DictReader(f))
    else:
        counts, samples = measure(jobs)
    summary, diff = reports(jobs, counts, samples)
    if not args.offline:
        row_order.output(COUNTERS, counts.values(), args.check)
        raw = csv_text(samples).encode()
        if args.check:
            require(gzip.decompress(RAW.read_bytes()) == raw, "changed replay records")
        else:
            RAW.write_bytes(gzip.compress(raw, mtime=0))
    row_order.output(ROOT/"summary.csv", summary, args.check)
    row_order.output(ROOT/"differences.csv", diff, args.check)


if __name__ == "__main__":
    main()
