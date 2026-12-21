"""Compare the 512-square outputs from resident RAM, files, grid and M2.

No live client required. Validate both inputs from the pre-registered
bench CSV and file-plan metadata through their original audit functions.
Matching SHA-256 is checked on all returned FP32 bytes.
"""
import argparse
import csv
import hashlib
import struct
import json
from pathlib import Path
from statistics import median
import sys

from candidates import CASES, check, match_plan, paths, read_checks
from check_rhs import check_log
from controls import records
from grid_trial import verify as verify_grid, PLAN
from usb_report import load as load_products


def sums(data):
    # The app reports a polynomial over raw FP32 words. The file client
    # uses a different recurrence and treats both signs of zero as zero.
    device = local = 0
    for (word,) in struct.iter_unpack("<I", data):
        device = (device*31 + word) & 0xffffffff
        local = ((local*16777619) ^ (0 if word == 0x80000000 else word)) & 0xffffffff
    return f"{device:08x}", f"{local:08x}"


def manifest(folder, files):
    out = {}
    for name in ("diagonal", "normal"):
        for r in files[name]:
            if r["round"] != 0:
                continue
            suffix = "+return" if r["pack_output"] else ""
            data = (folder / f"{name}-{r['format']}{suffix}.f32").read_bytes()
            sha = hashlib.sha256(data).hexdigest()
            if len(data) != 4*512**2 or r["output_sha256"] != sha:
                raise ValueError("wrong output file")
            if sha not in out:
                out[sha] = sums(data)
    if len(out) != 2:
        raise ValueError("expected two distinct outputs")
    return out


def compare(rows, checks, files, signatures, reference=None):
    seen = set()
    for r in files:
        shape = r["m"], r["k"], r["n"]
        method = r["format"]
        key = shape, method
        info = checks.get(key)
        tag = method, r["round"]
        if (shape != (512,)*3 or info is None or int(r["version"]) != 27 or
                r["output_sha256"] != info["sha256"] or
                signatures.get(info["sha256"]) != (info["checksum"], r["checksum"]) or
                r["different_from_rounded_fp64"] != int(info["different"]) or
                reference and info["sha256"] != reference or tag in seen):
            raise ValueError(f"inconsistent product for {tag}")
        seen.add(tag)
        if r["round"] != 0:
            continue
        ram = [x for x in rows if x["method"] == method and int(x["round"]) >= 0 and
               tuple(int(x[d]) for d in ("m","k","n")) == shape]
        if len(ram) != 6 or any(int(x["request_bytes"])-24 != r["encoded_bytes"] for x in ram):
            raise ValueError(f"resident and file requests differ for {method}")
        device = [x for x in files if x["format"] == method]
        if len(device) != 6:
            raise ValueError("incomplete six-round file trials")
        t_ram = median(int(x["device_us"])/int(x["reps"]) for x in ram)
        t_file = median(x["device_us"] for x in device)
        yield (r["case"], method, r["encoded_bytes"], 512*512, t_ram, t_file,
               f"{100*(t_file/t_ram-1):.4f}", info["sha256"])


def main():
    refs = {}
    check_log(Path("results/m2-rhs-1.log").read_text(), 1, refs)
    reference = refs[512,0]
    grid = verify_grid([json.loads(s) for s in Path("results/pi-v27-grid.jsonl").read_text().splitlines()],
                       json.loads(PLAN.read_text()))
    if len(grid) != 3 or any(row["sha256"] != reference for row in grid):
        raise ValueError("mismatch with grid and M2")
    files = load_products([Path("results/pi-v27-files.jsonl")], False)
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--derive", type=Path, help="write the two checksums from retained FP32 files")
    args = parser.parse_args()
    if args.derive:
        print(json.dumps(manifest(args.derive, files), sort_keys=True, indent=2))
        return
    raw = json.loads(Path("results/v27-output-sums.json").read_text())
    signatures = {key: tuple(pair) for key, pair in raw.items()}
    w = csv.writer(sys.stdout, lineterminator="\n")
    w.writerow(("case","method","payload_bytes","elements","resident_median_us",
                "file_device_median_us","device_change_percent","output_sha256"))
    for name in ("diagonal","normal"):
        src, log = paths("results/pi-v27", name)
        data, text = records(src), log.read_text()
        match_plan(name, data, records(Path("results/v27-inputs.csv")))
        list(check(name, data, text))
        kind, seed, _, _ = CASES[name]
        checked = read_checks(text, kind, seed)
        rows = list(compare(data, checked, files[name], signatures, reference if name == "diagonal" else None))
        if len(rows) != (6 if name == "diagonal" else 4):
            raise ValueError("missing method")
        w.writerows(sorted(rows))


if __name__ == "__main__":
    main()
