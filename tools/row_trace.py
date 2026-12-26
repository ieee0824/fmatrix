"""Capture cache-line runs from the unmodified order-study guest in both directions."""
import argparse
from pathlib import Path

from armprobe import probe
from armprobe.report import require
import row_order as bench


def capture(folder, first_slot="fixed"):
    folder.mkdir(parents=True, exist_ok=False)
    jobs = list(bench.prepare(first_slot=first_slot))
    require(len(jobs) == 90, "input count")
    out, markers = probe.build()
    for reverse, tag in enumerate(("forward", "reverse")):
        path = (folder/(tag+".lines")).resolve()
        seen = bench.run(out, markers, jobs, bool(reverse), lines=path)
        if not reverse:
            if first_slot == "fixed":
                bench.output(bench.REPORT/"qemu.csv", seen.values(), True)
            first = seen
        else:
            require(first == seen, "different QEMU counters")
        bench.output(folder/(tag+".csv"), seen.values(), False)
        print(tag, path.stat().st_size//4, "records including interval ends", flush=True)


if __name__ == "__main__":
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--dir", type=Path, required=True, help="new temporary directory for binary traces")
    p.add_argument("--first-slot", choices=("fixed", "natural", "tuned"), default="fixed")
    args = p.parse_args()
    capture(args.dir, args.first_slot)
