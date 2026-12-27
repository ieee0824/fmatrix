"""Count every right initialization and all output rows in two raspi0 boots per method."""
from argparse import ArgumentParser

from armprobe.report import require
import row_compact
import row_livecut
import row_recut
from row_order import output
from row_states_arm import measure


ROOT = row_livecut.ROOT/"arm"
METHODS = row_livecut.NAMES


def shape(method, items):
    p = items[1]
    base = row_livecut.base(method)
    left, work = row_livecut.costs(p)[method]
    rules = int(p.get(base+"_rules", -1))
    route = int(rules >= 0) + int(p.get(method+"_shared", 0))
    width = row_recut.FIXED.get(base, 0) if rules >= 0 else 0
    return left, work*2 if method == "dense" else work, route, width, max(0, rules)


def verify(inputs, counts):
    require(len(counts) == len(inputs)*len(METHODS)*2, "live-cut counter roster")
    for case, items in inputs.items():
        p = items[1]
        m, k = int(p["m"]), int(p["k"])
        for label in METHODS:
            base = row_livecut.base(label)
            left, work, route, width, rules = shape(label, items)
            for phase in ("setup", "full"):
                r = counts[case, phase, label]
                for key, v in (("m", m), ("k", k), ("left_B", left), ("work_B", work)):
                    require(int(r[key]) == v, f"{case} {phase} {label} {key}: {r[key]} != {v}")
                size = int(r["allocated_B"])
                require(int(r["insns"]) > 0 and (size >= left if phase == "setup" else size == 0),
                        "ARM live-cut allocation")
            if label not in row_livecut.CONTROLS:
                n = int(p[base+"_reads"]) + 2*rules if route else ((k+7)//8)*m
                require(int(r["work_read_B"]) >= 8*n and int(r["dst_read_B"]) == 0 and
                        int(r["dst_write_B"]) == 16*m, f"{case} {label} product traffic")
                if label.startswith("live-") and route != 2:
                    other = counts[case, "full", "stage-"+base]
                    for key in ("insns", "loads", "stores", "read_B", "write_B"):
                        require(r[key] == other[key], f"{case} {label} no-common changed {key}")


def main():
    ap = ArgumentParser(description=__doc__)
    ap.add_argument("--check", action="store_true")
    ap.add_argument("--offline", action="store_true")
    ap.add_argument("--smoke", action="store_true")
    args = ap.parse_args()
    require(not (args.smoke and (args.check or args.offline)), "smoke checks use QEMU only")
    path = ROOT/"counts.csv"
    inputs = {k: (None, r) for k, r in row_livecut.archive(not args.offline).items()}
    require(len(inputs) == 60, "live-cut roster")
    if args.smoke:
        inputs = {k: v for k, v in inputs.items() if k in {
            "states-nursery-128-sorted-plain", "states-mushroom-256-shuffle-mixed",
            "states-tic-512-shuffle-plain", "states-connect-512-shuffle-mixed",
            "coltree-4099-path", "coltree-4099-rescue"}}
        require(len(inputs) == 6, "smoke roster")
    if args.offline:
        saved = row_compact.read(path)
        counts = {(r["case"], r["phase"], r["method"]): r for r in saved}
        require(len(counts) == len(saved), "duplicate record")
    else:
        counts, _, _ = measure(inputs, methods=METHODS, replay=False, experiment="livecut",
                               roster=METHODS, layout=shape)
    verify(inputs, counts)
    if not args.smoke:
        output(path, counts.values(), args.check)
    print("verified", len(inputs), "inputs,", len(counts)//2, "products per boot")


if __name__ == "__main__":
    main()
