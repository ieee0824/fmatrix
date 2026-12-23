"""Check and pair identical ARM products in two opposite execution orders."""
import argparse
import csv
import json
from pathlib import Path
import struct
import subprocess
import sys

import probe


def run_once(directory, markers, suite, manifest, order, timeout):
    name = f"{suite}-{order}"
    reverse = order == "reverse"
    payload = directory / f"{suite}.bin"
    with payload.open("r+b") as f:
        f.seek(12)
        f.write(struct.pack("<I", int(reverse)))
    records = []

    def receive(words):
        for i, case in enumerate(manifest["Cases"], 1):
            tag, = words(1)
            if tag != i:
                raise AssertionError(f"{name}: expected case {i}, got {tag}")
            metadata = dict(suite=suite, case=case["Name"])
            metadata.update((key.lower(), val) for key, val in case.items()
                            if key not in ("Name", "Methods"))

            def add(method, phase, retained, work, arena):
                records.append(dict(metadata, method=method, phase=phase,
                                    retained_B=retained, work_B=work, arena_B=arena))

            for side, label in enumerate(("left", "right")):
                tag, = words(1)
                if tag != 0xff01 + side:
                    raise AssertionError(f"{name}: case {i}, could not load {label}")
                retained, arena = words(2)
                add(label, "input", retained, 0, arena)
            for method in sorted(case["Methods"], reverse=reverse):
                label = manifest["Names"][method]
                tag, = words(1)
                if tag != method + 1:
                    raise AssertionError(f"{name}: case {i}, expected {label}, got {tag}")
                retained, work, arena, bad = words(4)
                if bad:
                    raise AssertionError(f"{name}: case {i} {label} failed at {bad:#x}")
                if label == "stars":
                    lo, hi = words(2)
                    if (hi << 32 | lo) != case["Rank"]:
                        raise AssertionError(f"{name}: wrong star count in {case['Name']}")
                if label in ("scaled", "scaled-go", "unpacked", "scaled-runs"):
                    expect = (case["Factor"], case["Shear"], case["Bits"],
                              0 if label == "unpacked" else case["Packed"], case["Updates"])
                    if words(5) != expect:
                        raise AssertionError(f"{name}: representation mismatch in {case['Name']}")
                if label == "stream":
                    for side in ("left", "right"):
                        size, space = words(2)
                        add(label, "prepare-" + side, size, 0, space)
                add(label, "prepare", retained, work, arena)
                add(label, "mul", retained, work, 0)

    trace = probe.boot(directory, markers, name, payload, receive, timeout,
                       shift=7 if reverse else 3)[3:]
    if len(records) != len(trace):
        raise AssertionError(f"markers {len(trace)}, expected {len(records)}")
    for row, counters in zip(records, trace):
        row.update(counters)
        if row["phase"] == "mul" and row["dst_write_B"] < 8 * row["m"] * row["n"]:
            raise ValueError(f"unwritten outputs in {name}: {row}")
    return sorted(records, key=lambda r: (r["case"], r["method"], r["phase"]))


def measure(directory, markers, suite, timeout, methods):
    subprocess.run([directory / "input", "-out", directory, "-suite", suite,
                    "-methods", methods], check=True, cwd=probe.ROOT)
    manifest = json.loads((directory / f"{suite}.json").read_text())
    if len({c["Name"] for c in manifest["Cases"]}) != len(manifest["Cases"]):
        raise ValueError("duplicate case name")
    a = run_once(directory, markers, suite, manifest, "forward", timeout)
    b = run_once(directory, markers, suite, manifest, "reverse", timeout)
    if a != b:
        for left, right in zip(a, b):
            if left != right:
                raise AssertionError(f"order dependence in {suite}: {left} != {right}")
        raise AssertionError("inconsistent row count")
    products = [r for r in a if r["phase"] == "mul"]
    elements = sum(r["m"]*r["n"] for r in products)
    print(f"{suite}: {len(manifest['Cases'])} cases, {len(products)} products, "
          f"{elements} outputs per boot, both orders identical", file=sys.stderr)
    return a


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("suites", nargs="*", default=["pilot"])
    parser.add_argument("--timeout", type=float, default=600, help="seconds per boot")
    parser.add_argument("--methods", default="", help="optional comma-separated algorithm names")
    args = parser.parse_args()
    directory, markers = probe.build()
    subprocess.run(["go", "build", "-buildvcs=false", "-o", directory / "input",
                    "./tools/armprobe/input"], check=True, cwd=probe.ROOT)
    writer = None
    for suite in args.suites:
        records = measure(directory, markers, suite, args.timeout, args.methods)
        if writer is None:
            writer = csv.DictWriter(sys.stdout, list(records[0]), lineterminator="\n")
            writer.writeheader()
        writer.writerows(records)
        sys.stdout.flush()


if __name__ == "__main__":
    main()
