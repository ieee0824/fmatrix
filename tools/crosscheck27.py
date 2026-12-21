"""Compare the 512-square outputs from resident RAM, files, grid and M2.

No live client required. Validate both inputs from the pre-registered
bench CSV and file-plan metadata through their original audit functions.
Matching SHA-256 is checked on all returned FP32 bytes.
"""
import csv
import json
from pathlib import Path
from statistics import median
import sys

from candidates import CASES, check, match_plan, paths, read_checks
from check_rhs import check_log
from controls import records
from grid_trial import verify as verify_grid, PLAN
from usb_report import load as load_products


def compare(rows, checks, files, reference=None):
    seen = set()
    for r in files:
        shape = r["m"], r["k"], r["n"]
        method = r["format"]
        key = shape, method
        info = checks.get(key)
        tag = method, r["round"]
        if (shape != (512,)*3 or info is None or int(r["version"]) != 27 or
                r["output_sha256"] != info["sha256"] or r["checksum"] != info["checksum"] or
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
        rows = list(compare(data, checked, files[name], reference if name == "diagonal" else None))
        if len(rows) != (6 if name == "diagonal" else 4):
            raise ValueError("missing method")
        w.writerows(sorted(rows))


if __name__ == "__main__":
    main()
