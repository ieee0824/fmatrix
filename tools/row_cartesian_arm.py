"""Count the complete, exact raspi0 products (one thread, two boot orders)."""
from argparse import ArgumentParser

from armprobe.report import require
import row_cartesian as cart
import row_compact
from row_order import output
from row_states_arm import measure

ROOT = cart.ROOT/"arm"
METHODS = cart.NAMES


def shape(method, items):
    p = items[1]
    left, work = cart.costs(p)[method]
    if method in cart.CANDIDATES:
        return left, work, int(p["encoded"]), 0, 0
    rules = int(p.get(method+"_rules", -1))
    route = int(rules >= 0)+int(p.get(method+"_shared", 0))
    return left, 2*work if method == "dense" else work, route, 2 if route else 0, max(0, rules)


def verify(inputs, counts):
    require(len(counts) == 2*len(inputs)*len(METHODS), "cartesian counter roster")
    for name, items in inputs.items():
        p = items[1]
        m, k = int(p["m"]), int(p["k"])
        for label in METHODS:
            left, work, route, _, _ = shape(label, items)
            for phase in ("setup", "full"):
                r = counts[name, phase, label]
                for key, v in (("m", m), ("k", k), ("left_B", left), ("work_B", work)):
                    require(int(r[key]) == v, f"{name} {phase} {label} {key}: {r[key]} != {v}")
                size = int(r["allocated_B"])
                require(int(r["insns"]) > 0 and (size >= left if phase == "setup" else size == 0),
                        "ARM cartesian allocation")
            if label in cart.CANDIDATES:
                expand = route and label.startswith("expand")
                reads = 16*(m-int(p["pivot"])) if expand else 0
                require(int(r["dst_read_B"]) == reads and int(r["dst_write_B"]) == 16*m,
                        f"{name} {label} output traffic: {r['dst_read_B']}/{r['dst_write_B']}, expected {reads}/{16*m}")
                if expand:
                    require(int(r["work_read_B"]) == 0 and work == 0, "unexpected work area")
                elif route:
                    require(int(r["work_read_B"]) >= 8*m, "split reads at least one right half per row")


def take(r):
    m = int(r["m"])
    if r["source"] == "nursery":
        return m in (54, 864, 12960) and r["layout"] in ("original", "edit")
    if r["source"] == "synth":
        return m in (32, 4096)
    return m == 512


def main():
    ap = ArgumentParser(description=__doc__)
    ap.add_argument("--check", action="store_true")
    ap.add_argument("--offline", action="store_true")
    ap.add_argument("--smoke", action="store_true")
    ap.add_argument("--fast", action="store_true", help="use the separate ARMv6 kernel guest")
    args = ap.parse_args()
    require(not (args.smoke and (args.check or args.offline)), "smoke checks use QEMU only")
    path = ROOT/("fast.csv" if args.fast else "counts.csv")
    experiment = "cartesian-fast" if args.fast else "cartesian"
    inputs = {k: (None, r) for k, r in cart.archive(not args.offline).items() if take(r)}
    require(len(inputs) == 11, "cartesian roster")
    if args.smoke:
        inputs = {k: v for k, v in inputs.items() if int(v[1]["m"]) <= 54}
        require(len(inputs) == 3, "smoke roster")
    if args.offline:
        saved = row_compact.read(path)
        counts = {(r["case"], r["phase"], r["method"]): r for r in saved}
        require(len(counts) == len(saved), "duplicate record")
    else:
        counts, _, _ = measure(inputs, methods=METHODS, replay=False, experiment=experiment,
                               roster=METHODS, layout=shape)
    verify(inputs, counts)
    if not args.smoke:
        output(path, counts.values(), args.check)
    print("verified", len(inputs), "inputs,", len(counts)//2, "products per boot order")


if __name__ == "__main__":
    main()
