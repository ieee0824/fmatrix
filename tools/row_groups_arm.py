"""Replay the two registered sizes on one ARM1176 in both orders."""
import argparse
import csv
import struct

from armprobe import probe
from armprobe.report import require
import factor_inputs
import row_groups as controls
import row_order
from row_public_arm import evaluate

PATH = controls.ROOT/"qemu.csv"


def sizes_arm(r):
    sizes = controls.expected(r)
    # ARMv6 unpacks the dense right table to halfwords.
    sizes["dense"] = (int(r["m"])*128, 8*128)
    return sizes


def payload():
    refs = controls.archive(write=True)
    jobs = []
    for m in (256, 4096):
        for suite in controls.SUITES:
            name = f"{suite}-{m}"
            r = refs[name]
            raw = (controls.FIXTURES/(name+".pmm1")).read_bytes()
            factor_inputs.check(raw, r)
            data = bytearray(raw[32:])
            struct.pack_into("<2I", data, 24, int(r["rank"]), int(r["apply"]))
            jobs.append((dict(suite=suite, case=name, m=m, k=128), data, sizes_arm(r)))
    return jobs


def verify(rows):
    refs = controls.archive()
    names = [f"{s}-{m}" for m in (256, 4096) for s in controls.SUITES]
    require([(r["case"], r["method"]) for r in rows] ==
            [(name, v) for name in names for v in controls.NAMES], "different ARM roster")
    by_key = {(r["case"], r["method"]):r for r in rows}
    for name in names:
        spec = refs[name]
        sizes = sizes_arm(spec)
        for method in controls.NAMES:
            r = by_key[name, method]
            require((int(r["left_B"]), int(r["work_B"])) == sizes[method]
                    and int(r["total_B"]) == sum(sizes[method])
                    and int(r["dst_read_B"]) == 0 and int(r["dst_write_B"]) == 16*int(spec["m"]),
                    name+": operand sizes")
        selected = "direct8" if sum(sizes["direct8"]) < sum(sizes["group-four"]) else "group-four"
        same = [("smaller", selected)]
        if spec["apply"] == "0":
            same.extend((("group-four", "panel-four"), ("group-byte", "panel-byte")))
        for x, y in same:
            for field in ("insns", "read_B", "write_B", "loads", "stores"):
                require(by_key[name, x][field] == by_key[name, y][field], name+": changed no-op")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true")
    parser.add_argument("--offline", action="store_true")
    args = parser.parse_args()
    if args.offline:
        with PATH.open() as f:
            verify(list(csv.DictReader(f)))
        return
    jobs = payload()
    out, markers = probe.build(groups=True)
    data = evaluate(out, markers, jobs, False, controls.NAMES)
    require(data == evaluate(out, markers, jobs, True, controls.NAMES), "changed ARM counters")
    verify(list(data.values()))
    row_order.output(PATH, data.values(), args.check)


if __name__ == "__main__":
    main()
