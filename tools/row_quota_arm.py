"""Check the unrolled and pair-table kernels on a bare ARM1176."""
import argparse

from armprobe import probe
from armprobe.report import require
import row_compact
import row_compact_arm
import row_match
import row_match_arm
import row_order

NAMES = ("direct8", "direct16", "matched", "quota5", "quota6")
FILE = row_match.ROOT.parent/"quota"/"armv6.csv"
# Complete products in this guest (Go 1.27.5), including all dispatch,
# table construction and fixed entry/exit overhead.
COUNTS = {"direct8": (86, 106), "direct16": (71, 72), "quota5": (56, 10495), "quota6": (47, 12141)}


def shape(method, items):
    if method in ("direct8", "matched"):
        return row_match_arm.shape(method, items)
    if method == "direct16":
        return row_match_arm.shape("direct8", items)
    return 12*int(items[1]["m"]), {"quota5": 8856, "quota6": 12600}[method], 0, 0, 0


def verify(rows, jobs):
    require(len(rows) == 2*len(NAMES)*len(jobs), "wrong ARM count")
    for name, items in jobs.items():
        m = int(items[1]["m"])
        for method in NAMES:
            left, work, spills, _, _ = shape(method, items)
            for phase in ("setup", "full"):
                r = rows[name, phase, method]
                require((int(r["left_B"]), int(r["work_B"])) == (left, work) and int(r["insns"]) > 0
                        and int(r["m"]) == m and int(r["k"]) == 128, "size")
                if phase == "setup":
                    require(int(r["allocated_B"]) >= left and int(r["dst_read_B"]) == int(r["dst_write_B"]) == 0,
                            "setup touched output")
                else:
                    require(int(r["allocated_B"]) == 0 and int(r["dst_read_B"]) == 16*spills
                            and int(r["dst_write_B"]) == 16*(m+spills), name+": wrong output traffic")
                    if method.startswith("quota"):
                        require(int(r["work_read_B"]) == 8*m*int(method[-1]), "unexpected pair loads")
                    if method in COUNTS:
                        slope, fixed = COUNTS[method]
                        require(int(r["insns"]) == slope*m+fixed, name+": changed kernel or setup")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--offline", action="store_true")
    parser.add_argument("--check", action="store_true")
    args = parser.parse_args()
    refs = row_match.archive(not args.offline, include_worst=True)
    jobs = {k: (None, r) for k, r in refs.items() if int(r["m"]) in (256, 4096)
            or (r["suite"] == "random" and int(r["m"]) in (1024, 16384))}
    require(len(jobs) == 9, "ARM roster")
    if args.offline:
        stored = row_compact.read(FILE)
        require(len(stored) == 2*len(NAMES)*len(jobs), "missing ARM records")
        verify({(r["case"], r["phase"], r["method"]): r for r in stored}, jobs)
        return
    out, markers = probe.build(quota=True)

    def boot(reverse):
        return row_compact_arm.evaluate(out, markers, jobs, reverse, names=NAMES, layout=shape,
                                        fixtures=row_match.FIXTURES)
    rows = boot(False)
    verify(rows, jobs)
    require(rows == boot(True), "different ARM counters")
    row_order.output(FILE, rows.values(), args.check)


if __name__ == "__main__":
    main()
