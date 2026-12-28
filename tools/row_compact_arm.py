"""Measure plan construction from column lists and a complete ARMv6 product."""
import argparse
import struct

from armprobe import probe
from armprobe.report import require
import row_compact as compact
import row_order

NAMES = ("direct8", "compact", "spread")
FILE = compact.ROOT/"armv6.csv"


def inventory(write=False):
    old = compact.archive(write)
    new = compact.archive(False, True)
    require(old.keys() == new.keys(), "ARM inputs")
    return {key:(None, r, new[key]) for key, r in old.items()}


def shape(method, specs):
    if method == "direct8":
        return int(specs[1]["m"])*int(specs[1]["degree"]), 0, 0, 0, 0
    r = specs[NAMES.index(method)]
    return tuple(int(r[k]) for k in ("LeftB", "WorkB", "Added", "Panels", "Steps"))


def evaluate(out, markers, jobs, reverse, *, names=NAMES, layout=shape, fixtures=compact.FIXTURES,
             variant=None, lines=None, every_access=False, static_left=0, borrowed=False):
    # Shared read-only decoder bytes count toward the reported plan
    # footprint but never come from the guest's allocation arena.
    require(static_left == 0 or (static_left > 0 and len(names) == 1), "shared decoder")
    body = bytearray(32)
    for key, items in jobs.items():
        data = bytearray((fixtures/(key+".pmm1")).read_bytes()[32:])
        struct.pack_into("<I", data, 24, int(items[1]["degree"]))
        if variant is not None:
            struct.pack_into("<I", data, 28, variant)
        body.extend(data)
    require(len(body) <= 96 << 20, "ARM input capacity")
    struct.pack_into("<4I", body, 0, 0x31584449, len(body), len(jobs), reverse)
    path = out/"compact.bin"
    path.write_bytes(body)
    direction = -1 if reverse else 1
    measured = {}

    def receive(words):
        for key in list(jobs)[::direction]:
            items = jobs[key]
            labels = dict(case=key, m=int(items[1]["m"]), k=int(items[1]["k"]))
            for idx, method in enumerate(names):
                got, allocated, added, panels, steps = words(5)
                left, work, a, p, s = layout(method, items)
                external = static_left + (labels["m"]*labels["k"] if borrowed else 0)
                require(idx == got and (a, p, s) == (added, panels, steps) and allocated+external >= left,
                        f"{key} {method}: setup {(got,allocated,added,panels,steps)}, "
                        f"expected {(idx,left-external,a,p,s)} (allocation is a lower bound)")
                measured[key, "setup", method] = dict(labels, phase="setup", method=method, left_B=left,
                                                   work_B=work, allocated_B=allocated)
            for method in names[::direction]:
                idx, left, work = words(3)
                require(idx == names.index(method) and (left, work) == layout(method, items)[:2], key+": layout")
                bad, = words(1)
                if bad:
                    raise ValueError(f"{key}, {method} output {bad-1} got/want {words(2)}")
                measured[key, "full", method] = dict(labels, phase="full", method=method, left_B=left,
                                                    work_B=work, allocated_B=0)
    mode = "reverse" if reverse else "forward"
    if variant is not None:
        mode += "-"+str(variant)
    counts = probe.boot(out, markers, mode, path, receive, timeout=900, shift=1 if reverse else 3,
                        detail=True, lines=lines, every_access=every_access)
    for r, stats in zip(measured.values(), counts[3:], strict=True):
        r.update(stats)
    print(mode, len(measured)//2, "plans and products checked", flush=True)
    return measured


def verify(rows, jobs):
    require(len(rows) == 6*len(jobs), "wrong ARM count")
    for name, items in jobs.items():
        for phase in ("setup", "full"):
            for method in NAMES:
                r = rows[name, phase, method]
                left, work = shape(method, items)[:2]
                require((int(r["left_B"]), int(r["work_B"])) == (left, work) and int(r["insns"])>0
                        and int(r["dst_read_B"]) == 0 and int(r["m"]) == int(items[1]["m"]), "size")
                if phase == "setup":
                    require(int(r["allocated_B"]) >= left and int(r["dst_write_B"]) == 0, "setup")
                else:
                    require(int(r["allocated_B"]) == 0 and int(r["dst_write_B"]) == 16*int(r["m"]), "output")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true")
    parser.add_argument("--offline", action="store_true")
    args = parser.parse_args()
    jobs = inventory(not args.offline)
    if args.offline:
        stored = compact.read(FILE)
        require(len(stored) == 114, "missing ARM cases")
        verify({(r["case"], r["phase"], r["method"]):r for r in stored}, jobs)
    else:
        folder, pcs = probe.build(compact=True)
        rows = evaluate(folder, pcs, jobs, False)
        verify(rows, jobs)
        require(rows == evaluate(folder, pcs, jobs, True), "different ARM counters")
        row_order.output(FILE, rows.values(), args.check)
