"""Check a full-rank 8192-square product. Only 'run' uses the attached Zero."""
import argparse
from datetime import datetime
import json
import math
import os
from pathlib import Path
import re
import subprocess
import sys
import time

from products import Case, digest, inputs

N, W = 8192, 1024
CASE = Case("tiles-8192", "diagonal", 2011, (N, N, N), ("patch16-combined+return",))
PLAN = Path("results/tiles-8192-plan.json")
REF = Path("results/tiles-8192-ref.json")
TOTALS = ("m", "k", "n", "input_bytes", "output_bytes", "encoded_bytes",
          "max_request_bytes", "max_product_bytes", "max_request_plus_product_bytes")
PARTS = ("first_column", "m", "k", "n", "format", "mode", "input_bytes",
         "encoded_bytes", "output_bytes", "stream", "fits")


def plan(rec):
    if any(part.get("first_row", 0) for part in rec["tiles"]):
        raise ValueError("unexpected row split")
    out = {k: rec[k] for k in TOTALS}
    tiles = out["tiles"] = [{k: part[k] for k in PARTS} for part in rec["tiles"]]
    if [part["first_column"] for part in tiles] != list(range(0, N, W)):
        raise ValueError("missing, duplicate or reordered columns")
    for part in tiles:
        if ((part["m"], part["k"], part["n"]) != (N, N, W) or
                part["format"] != "patch16-combined" or part["mode"] != 54 or
                not part["stream"] or not part["fits"] or
                not 0 < part["encoded_bytes"] + 24 <= 129 << 20 or
                part["input_bytes"] != 4*N*(N+W) or part["output_bytes"] != 4*N*W):
            raise ValueError("bad tile plan")
    sizes = [part["encoded_bytes"] for part in tiles]
    want = (N, N, N, 8*N*N, 4*N*N, sum(sizes), max(sizes)+24,
            4*N*W, max(sizes)+24+4*N*W)
    if tuple(out[k] for k in TOTALS) != want:
        raise ValueError("inconsistent payload or memory accounting")
    return out


def reference():
    ref = json.loads(REF.read_text())
    hashes = {file: sha for sha, file in
              (line.split() for line in Path("results/files.sha256").read_text().splitlines())}
    for side in ("a", "b"):
        if ref[side+"_sha256"] != hashes[f"build/{CASE.directory}/{side}.f32"]:
            raise ValueError("unexpected reference input")
    if (ref["n"] != N or ref["tile_cols"] != W or len(ref["checksums"]) != N//W
            or not re.fullmatch("[a-f0-9]{64}", ref["output_sha256"]) or
            any(not re.fullmatch("[a-f0-9]{8}", h) for h in ref["checksums"])):
        raise ValueError("invalid independent reference")
    return ref


def audit(rec, expected, ref, *, version=27):
    if plan(rec) != expected:
        raise ValueError("device request differs from offline plan")
    if rec["output_sha256"] != ref["output_sha256"]:
        raise ValueError("whole file differs from independent int32 product")
    tiles = rec["tiles"]
    previous = None
    for part, h in zip(tiles, ref["checksums"], strict=True):
        stamp = datetime.fromisoformat(part["utc"].replace("Z", "+00:00"))
        if stamp.tzinfo is None or previous and stamp <= previous:
            raise ValueError("timestamp ordering")
        previous = stamp
        size, packed = part["returned_bytes"], part["packed_chunks"]
        if (part["version"] != version or part["verifier"] not in ("go-fp64", "accelerate-fp64-exact")
                or part["max_normalized_error"] != 0 or part["different_from_rounded_fp64"] != 0
                or part["verified_elements"] != N*W or part["checksum"] != h
                or not 0 < size <= 4*N*W or not 0 <= packed <= (4*N*W)//(512 << 10)
                or (packed != 0) != (size < 4*N*W)):
            raise ValueError("tile verification or return size")
        times = [part[k+"_ns"] for k in ("upload", "command", "download")]
        if (min(times) <= 0 or part["prepare_ns"] < 0 or
                not 0 < part["device_us"]*1000 <= part["command_ns"] or
                sum(times) > part["transfer_compute_ns"]):
            raise ValueError("invalid transfer timings")
    for key in ("verified_elements", "device_us", "transfer_compute_ns", "returned_bytes"):
        if rec[key] != sum(t[key] for t in tiles):
            raise ValueError(f"bad total {key}")
    if (rec["prepare_ns"] < sum(t["prepare_ns"] for t in tiles) or
            rec["prepare_ns"] + rec["transfer_compute_ns"] > rec["process_ns"] or
            not all(math.isfinite(rec[k]) and rec[k] >= 0 for k in ("load1_before", "load1_after"))):
        raise ValueError("bad process times or load")
    report = {key: rec[key] for key in (*TOTALS, "returned_bytes", "verified_elements",
              "output_sha256", "device_us", "prepare_ns", "transfer_compute_ns", "process_ns",
              "load1_before", "load1_after")}
    report.update(tile_count=len(tiles), tile_cols=W,
                  verifiers=sorted({p["verifier"] for p in tiles}))
    if "budget_bytes" in rec:
        if (rec["budget_bytes"]!=40 << 20 or rec["max_request_plus_product_bytes"]>rec["budget_bytes"]
                or rec["dense_requests_bytes"] != sum(t["input_bytes"]+24 for t in tiles)
                or not 0 < rec["layout_ns"] <= rec["process_ns"]-rec["transfer_compute_ns"]-rec["prepare_ns"]):
            raise ValueError("bad automatic sizing or timing")
        for key in ("budget_bytes","layout_ns","dense_requests_bytes"):
            report[key] = rec[key]
    for key in ("upload_ns", "command_ns", "download_ns", "packed_chunks"):
        report[key] = sum(t[key] for t in tiles)
    return report


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("op", choices=("plan", "run", "audit"))
    p.add_argument("--client", default="build/fmctl")
    p.add_argument("--generator", default="build/fmfiles")
    p.add_argument("--record", type=Path, default=Path("results/pi-v27-tiles.json"))
    p.add_argument("--out", type=Path, default=Path("build/tiles-8192/c.f32"))
    p.add_argument("--fit",action="store_true",help="automatically fit 40 MiB instead of fixing the width")
    args = p.parse_args()
    if args.op == "audit":
        raw = json.loads(args.record.read_text())
        info = audit(raw, json.loads(PLAN.read_text()), reference())
        info["retries"] = args.record.with_suffix(".log").read_text().count("retry after serial timeout")
        print(json.dumps(info, indent=2))
        return
    size = ["-tile-mib","40","-tile-packed"] if args.fit else ["-tile-cols",str(W)]
    cmd = [args.client, *inputs(CASE, args.generator), "-format", "patch16-combined",
           *size, "-pack-output", "-plan-version", "27"]
    expected = plan(json.loads(subprocess.check_output([*cmd, "plan"])))
    if args.op == "plan":
        print(json.dumps(expected, indent=2))
        return
    if expected != json.loads(PLAN.read_text()):
        raise ValueError("changed plan, USB has not been opened")
    ref = reference()
    if (args.out.parents[0] not in (Path("build"), Path("build")/CASE.directory)
            or args.out.exists()):
        p.error("--out must be a new file in build/ or build/tiles-8192/")
    load = os.getloadavg()[0]
    start = time.perf_counter_ns()
    raw = json.loads(subprocess.check_output([*cmd, "-progress", "-verify", "-out", args.out, "mul"]))
    raw.update(process_ns=time.perf_counter_ns()-start, load1_before=load, load1_after=os.getloadavg()[0])
    print(json.dumps(raw, indent=2), flush=True)
    if args.out.stat().st_size != 4*N*N or digest(args.out) != ref["output_sha256"]:
        raise ValueError("on-disk product differs")
    audit(raw, expected, ref)
    print(f"PASS {N*N} elements, {N//W} tile checksums and whole-file digest", file=sys.stderr)


if __name__ == "__main__":
    main()
