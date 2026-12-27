"""Check exact folded setup counts and unchanged products on ARM1176."""
from argparse import ArgumentParser

from armprobe.report import require
import row_compact
import row_radix as family
from row_digits_arm import take
from row_fold import METHODS, ROOT as FOLD, predictor
from row_order import output
from row_states_arm import measure

ROOT = FOLD/"arm"


def shape(method, items):
    r = items[1]
    label = predictor(method)
    left, work = family.costs(r)[label]
    encoded = int(r[label+"_encoded"])
    return left, work, encoded, work//8 if encoded else 0, 0


def verify(inputs, counts):
    require(len(counts) == 2*len(inputs)*len(METHODS), "fold counters")
    for name, items in inputs.items():
        p = items[1]
        m, k = int(p["m"]), int(p["k"])
        for method in METHODS:
            left, work, route, _, _ = shape(method, items)
            for phase in ("setup", "full"):
                r = counts[name, phase, method]
                for key, v in (("m", m), ("k", k), ("left_B", left), ("work_B", work)):
                    require(int(r[key]) == v, f"{name} {phase} {method} {key}: {r[key]} != {v}")
                size = int(r["allocated_B"])
                require(int(r["insns"]) > 0 and (size >= left if phase == "setup" else size == 0),
                        "fold allocation")
            touched = int(p[predictor(method)+"_corrected"])
            require(int(r["dst_read_B"]) == 16*touched and int(r["dst_write_B"]) == 16*(m+touched),
                    f"{name} {method} output traffic")
            if route:
                require(int(r["work_read_B"]) >= 8*m, "missing table reads")


def main():
    ap = ArgumentParser(description=__doc__)
    ap.add_argument("--check", action="store_true")
    ap.add_argument("--offline", action="store_true")
    ap.add_argument("--smoke", action="store_true")
    args = ap.parse_args()
    require(not (args.smoke and (args.check or args.offline)), "smoke checks use QEMU only")
    path = ROOT/"counts.csv"
    inputs = {k: (None, r) for k, r in family.archive(not args.offline).items() if take(r)}
    require(len(inputs) == 16, "fold roster")
    if args.smoke:
        inputs = {k: v for k, v in inputs.items() if int(v[1]["m"]) <= 625}
        require(len(inputs) == 4, "smoke roster")
    if args.offline:
        saved = row_compact.read(path)
        counts = {(r["case"], r["phase"], r["method"]): r for r in saved}
        require(len(counts) == len(saved), "duplicate record")
    else:
        counts, _, _ = measure(inputs, methods=METHODS, replay=False, experiment="fold",
                               roster=METHODS, layout=shape)
    verify(inputs, counts)
    if not args.smoke:
        output(path, counts.values(), args.check)
    print("verified", len(inputs), "inputs,", len(counts)//2, "products per boot order")


if __name__ == "__main__":
    main()
