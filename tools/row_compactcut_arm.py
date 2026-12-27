"""Compare builder memory and dynamic instructions across two raspi0 boots."""
from argparse import ArgumentParser

from armprobe.report import require
import row_compact
import row_compactcut
import row_recut_arm
from row_order import output
from row_states_arm import measure


ROOT = row_compactcut.ROOT / "arm"


def shape(method, items):
    return row_recut_arm.shape(row_compactcut.underlying(method), items)


def verify(inputs, counts, methods):
    require(len(counts) == len(inputs) * len(methods) * 2, "ARM compactcut roster")
    for case, items in inputs.items():
        m, k = int(items[1]["m"]), int(items[1]["k"])
        for label in methods:
            base = row_compactcut.underlying(label)
            left, work, route, _, rules = shape(label, items)
            for phase in ("setup", "full"):
                r = counts[case, phase, label]
                for key, v in (("m", m), ("k", k), ("left_B", left), ("work_B", work)):
                    require(int(r[key]) == v, f"{case} {phase} {label} {key}: {r[key]} != {v}")
                size = int(r["allocated_B"])
                require(int(r["insns"]) > 0 and (size >= left if phase == "setup" else size == 0),
                        "ARM compactcut allocation")
            n = int(items[1][base+"_reads"]) + 2*rules if route else ((k+7)//8)*m
            require(int(r["work_read_B"]) >= 8*n and int(r["dst_read_B"]) == 0 and
                    int(r["dst_write_B"]) == 16*m, f"{case} {label} invalid product traffic")
            original = counts[case, "full", base]
            # L1 indices can differ because the setup arena layout changes.
            for key in ("insns", "loads", "stores", "read_B", "write_B", "work_read_B", "bcc", "taken"):
                require(original[key] == r[key], f"{case} {label} changed product {key}")


def main():
    ap = ArgumentParser(description=__doc__)
    ap.add_argument("--check", action="store_true")
    ap.add_argument("--offline", action="store_true")
    ap.add_argument("--smoke", action="store_true", help="check four inputs without writing results")
    ap.add_argument("--lists", action="store_true", help="include the row-list encoder in the crossover")
    args = ap.parse_args()
    methods = row_compactcut.LIST_NAMES if args.lists else row_compactcut.NAMES
    experiment = "listcut" if args.lists else "compactcut"
    require(not (args.smoke and (args.offline or args.check)), "smoke checks use QEMU only")
    path = ROOT / ("lists.csv" if args.lists else "counts.csv")
    inputs = {k: (None, r) for k, r in row_compactcut.archive(not args.offline).items()}
    require(len(inputs) == 60, "compactcut input roster")
    if args.smoke:
        inputs = {k: v for k, v in inputs.items() if k in {
            "states-tic-512-shuffle-plain", "states-connect-512-shuffle-mixed",
            "coltree-4099-random64", "coltree-4099-opposite"}}
        require(len(inputs) == 4, "smoke roster")
    if args.offline:
        saved = row_compact.read(path)
        counts = {(r["case"], r["phase"], r["method"]): r for r in saved}
        require(len(saved) == len(counts), "duplicate record")
    else:
        counts, _, _ = measure(inputs, methods=methods, replay=False, experiment=experiment,
                               roster=methods, layout=shape)
    verify(inputs, counts, methods)
    if not args.smoke:
        output(path, counts.values(), args.check)
    print("verified", len(inputs), "inputs,", len(counts)//2, "products per boot")


if __name__ == "__main__":
    main()
