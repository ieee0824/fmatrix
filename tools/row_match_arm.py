"""Time-accounting controls for setup and full ARM1176 products with spills."""
import argparse
from armprobe import probe
from armprobe.report import require
import row_compact
import row_compact_arm
import row_match
import row_order

NAMES = ("direct8", "matched")
FILE = row_match.ROOT/"armv6.csv"


def shape(method, items):
    r = items[1]
    if method=="direct8":
        return int(r["direct_B"]), 0, 0, 0, 0
    return int(r["left_B"]), int(r["work_B"]), int(r["spills"]), 0, 0


def verify(rows, jobs):
    require(len(rows)==4*len(jobs), "wrong ARM count")
    for name, items in jobs.items():
        m = int(items[1]["m"])
        for method in NAMES:
            left, work, spills, _, _ = shape(method, items)
            for phase in ("setup","full"):
                r = rows[name,phase,method]
                require((int(r["left_B"]),int(r["work_B"]))==(left,work) and int(r["insns"])>0
                        and int(r["m"])==m and int(r["k"])==128, "size")
                if phase=="setup":
                    require(int(r["allocated_B"])>=left and int(r["dst_read_B"])==int(r["dst_write_B"])==0,
                            "setup touched output")
                else:
                    require(int(r["allocated_B"])==0 and int(r["dst_read_B"])==16*spills
                            and int(r["dst_write_B"])==16*(m+spills), name+": wrong exception traffic")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--offline", action="store_true")
    parser.add_argument("--check", action="store_true")
    args = parser.parse_args()
    refs = row_match.archive(not args.offline, include_worst=True)
    jobs = {k:(None,r) for k,r in refs.items() if int(r["m"]) in (256,4096)}
    require(len(jobs)==7, "ARM roster")
    if args.offline:
        stored = row_compact.read(FILE)
        require(len(stored)==28,"missing ARM records")
        verify({(r["case"],r["phase"],r["method"]):r for r in stored},jobs)
        return
    out, markers = probe.build(match=True)
    def boot(reverse):
        return row_compact_arm.evaluate(out, markers, jobs, reverse, names=NAMES, layout=shape,
                                        fixtures=row_match.FIXTURES)
    rows = boot(False)
    verify(rows,jobs)
    require(rows==boot(True),"different ARM counters")
    row_order.output(FILE, rows.values(), args.check)


if __name__=="__main__":
    main()
