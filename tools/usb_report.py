"""Audit and summarize the JSONL files and sibling .log files from products.py.

Run from the repository root. With --all every planned case is required.
Each row compares methods in the same round, on the same firmware and input.
"""
import argparse
from collections import Counter, defaultdict
import csv
import json
import math
from pathlib import Path
import re
from statistics import median
import sys

from products import CASES, trials

# The measurement host has eight logical CPUs. This is only a sensitivity
# analysis. A Darwin load average is not a direct measure of CPU utilization.
HOST_CPUS = 8


def load_range(record):
    values = [record[k] for k in ("load1_before", "load1_after")]
    if not all(math.isfinite(x) and x >= 0 for x in values):
        raise ValueError("invalid host load")
    return min(values), max(values)


def similar_load(base, other):
    # Use the endpoints, not just their average. A pair that crosses a load
    # spike cannot be considered stable simply because both means agree.
    x, y = load_range(base), load_range(other)
    high = max(x[1], y[1])
    return high <= HOST_CPUS and high - min(x[0], y[0]) <= 1


def method(rec):
    return rec["format"] + ("+return" if rec["pack_output"] else "")


def retry_counts(text):
    current = None
    counts = Counter()
    for line in text.splitlines():
        fields = line.split()
        if len(fields) == 3 and fields[0] in CASES:
            current = fields[0], fields[1], int(fields[2])
            if current in counts:
                raise ValueError(f"duplicate log record {current}")
            counts[current] = 0
        elif "retry after serial timeout" in line:
            if current is None:
                raise ValueError("unidentified retry")
            counts[current] += 1
    return counts


def read_file(path):
    retries = retry_counts(path.with_suffix(".log").read_text())
    for line in path.read_text().splitlines():
        rec = json.loads(line)
        key = rec["case"], method(rec), rec["round"]
        if key not in retries:
            raise ValueError(f"{path}: missing log entry {key}")
        rec["retries"] = retries.pop(key)
        yield rec
    if retries:
        raise ValueError(f"{path}: incomplete log {list(retries)}")


def read_plans():
    plans = {}
    for version in (20, 22, 23, 24, 27):
        seen = set()
        for line in Path(f"results/plan-v{version}.jsonl").read_text().splitlines():
            plan = json.loads(line)
            key = plan["case"], method(plan)
            if key in seen or key in plans and plans[key] != plan:
                raise ValueError(f"duplicate or inconsistent plan {key}")
            seen.add(key)
            plans[key] = plan
    expected = {(name, fmt) for name, case in CASES.items() for fmt in case.formats}
    if set(plans) != expected:
        raise ValueError("plan and case definitions differ")
    return plans


def load(paths, require_all):
    plans = read_plans()
    by_case = defaultdict(list)
    outputs = {}
    for path in paths:
        for rec in read_file(path):
            name = rec["case"]
            case = CASES[name]
            plan = plans[name, method(rec)]
            if not all(rec.get(key) == v for key, v in plan.items()):
                raise ValueError(f"{name}: differs from offline plan")
            m, k, n = case.dims
            size = rec["returned_bytes"]
            packed = rec["packed_chunks"]
            if (not rec["stream"] or not rec["fits"] or rec["verified_elements"] != m*n
                    or rec["input_bytes"] != 4*(m+n)*k or rec["output_bytes"] != 4*m*n
                    or not 0 < size <= 4*m*n or not 0 <= packed <= (4*m*n+524287)//524288
                    or (size < 4*m*n) != (packed != 0)
                    or (packed and not rec["pack_output"])
                    or (rec["pack_output"] and rec["version"] < 20)
                    or not 0 <= rec["max_normalized_error"] <= 2e-5
                    or not 0 <= rec["different_from_rounded_fp64"] <= m*n
                    or not re.fullmatch("[0-9a-f]{64}", rec["output_sha256"])):
                raise ValueError(f"{name}: bad payload or incorrect result")
            if case.kind in ("blocks", "chess", "axes", "mnist", "mnist-cross", "mnist-tail", "diagonal") and rec["different_from_rounded_fp64"]:
                raise ValueError(f"{name}: different from once-rounded result")
            # Also covers ram vs row16 and panels vs output-random.
            identity = (rec["output_sha256"], rec["checksum"])
            if outputs.setdefault(case.directory, identity) != identity:
                raise ValueError(f"{case.directory}: result differs across trials")
            stages = [rec[field+"_ns"] for field in ("upload", "command", "download")]
            if (min(stages) <= 0 or sum(stages) > rec["transfer_compute_ns"] or
                    rec["prepare_ns"] < 0 or rec["device_us"] <= 0):
                raise ValueError(f"{name}: inconsistent timings")
            rec["total_ns"] = rec["transfer_compute_ns"] + rec["prepare_ns"]
            by_case[name].append(rec)
    if not by_case or require_all and set(by_case) != set(CASES):
        raise ValueError(f"missing cases {set(CASES)-set(by_case)}")
    for name, rows in by_case.items():
        if len({r["version"] for r in rows}) != 1:
            raise ValueError(f"{name}: mixed firmware versions")
        order = [(r["round"], r["order"], method(r)) for r in rows]
        if order != list(trials(CASES[name])):
            raise ValueError(f"{name}: missing, repeated or reordered trial")
    return by_case


def summarize(name, trials_for_case):
    case = CASES[name]
    grouped = {f: [r for r in trials_for_case if method(r) == f] for f in case.formats}
    base = case.formats[0]
    for fmt, rows in grouped.items():
        first = rows[0]
        out = dict(case=name, shape="x".join(map(str, case.dims)), version=first["version"],
                   method=fmt, rounds=len(rows), retries=sum(r["retries"] for r in rows))
        for key in ("input_bytes", "encoded_bytes", "output_bytes", "returned_bytes",
                    "packed_chunks", "verified_elements", "different_from_rounded_fp64",
                    "max_normalized_error"):
            if len({r[key] for r in rows}) != 1:
                raise ValueError(f"{name}: {key} changed between repeats")
            out[key] = first[key]
        for field in ("prepare", "upload", "command", "download", "transfer_compute", "total"):
            out[field+"_ms"] = f'{median(r[field+"_ns"] for r in rows)/1e6:.3f}'
        out["device_ms"] = f'{median(r["device_us"] for r in rows)/1e3:.3f}'
        out["base"] = base if len(grouped) > 1 else ""
        ratios = [b["total_ns"]/r["total_ns"] for b, r in zip(grouped[base], rows)]
        clean = [q for q, b, r in zip(ratios, grouped[base], rows)
                 if not r["retries"] and not b["retries"]]
        for key, value in (("paired_total_ratio", median(ratios)),
                           ("paired_min", min(ratios)), ("paired_max", max(ratios)),
                           ("paired_no_retry_ratio", median(clean) if clean else None)):
            out[key] = f"{value:.4f}" if out["base"] and value is not None else ""
        out["no_retry_pairs"] = len(clean) if out["base"] else ""
        loads = [load_range(r) for r in rows]
        out["min_load1"] = f"{min(lo for lo, hi in loads):.3f}"
        out["max_load1"] = f"{max(hi for lo, hi in loads):.3f}"
        pairs = list(zip(ratios, grouped[base], rows)) if fmt != base else []
        matched = [q for q, b, r in pairs
                   if not r["retries"] and not b["retries"] and similar_load(b, r)]
        out["matched_load_pairs"] = len(matched) if pairs else ""
        out["matched_load_ratio"] = f"{median(matched):.4f}" if matched else ""
        for key, base_first in (("base_first_ratio", True), ("base_last_ratio", False)):
            subset = [q for q, b, r in pairs if (b["order"] < r["order"]) == base_first]
            out[key] = f"{median(subset):.4f}" if subset else ""
        out["output_sha256"] = first["output_sha256"]
        yield out


def check_repeat(first, second):
    # load() already checks the sequence and identities within each session.
    # Keep the distributions separate and pair only within a session.
    fields = ("case", "round", "order", "format", "pack_output", "version",
              "mode", "checksum", "output_sha256", "encoded_bytes", "returned_bytes")
    for name, rows in second.items():
        if name not in first or len(rows) != len(first[name]):
            raise ValueError("repeat has no matching series")
        for a, b in zip(first[name], rows):
            if any(a[k] != b[k] for k in fields):
                raise ValueError(f"{name}: repeat differs from reference")


if __name__ == "__main__":
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--all", action="store_true")
    p.add_argument("--reference", type=Path, help="check a second run of the same firmware")
    p.add_argument("files", type=Path, nargs="+")
    args = p.parse_args()
    data = load(args.files, args.all)
    if args.reference:
        check_repeat(load([args.reference], False), data)
    records = [rec for name in CASES if name in data for rec in summarize(name, data[name])]
    writer = csv.DictWriter(sys.stdout, fieldnames=list(records[0]), lineterminator="\n")
    writer.writeheader()
    writer.writerows(records)
