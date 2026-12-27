"""Check truncated two-axis tables, cell repairs and output traffic on the ARM1176 guest."""
from argparse import ArgumentParser
from armprobe.report import require
import row_compact
import row_ragged as family
from row_order import output
from row_states_arm import measure

ROOT = family.ROOT/"arm"
METHODS = family.NAMES


def take(r):
    return r["source"] in ("nursery", "car", "balance", "tic") and r["suite"] != "prefix"


def shape(method, items):
    p = items[1]
    left, work = family.costs(p)[method]
    encoded, size = 0, 0
    if method in METHODS[4:]:
        encoded = int(p[method.removesuffix("-go").removesuffix("-fast").removesuffix("-plain")+"_encoded"])
        if encoded:
            size = work//8
    return left, 2*work if method == "dense" else work, encoded, size, 0


def verify(inputs, counts):
    require(len(counts) == 2*len(inputs)*len(METHODS), "ragged counter roster")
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
                        "ragged allocation")
            if label in METHODS[4:]:
                touched = int(p[label.removesuffix("-go").removesuffix("-fast").removesuffix("-plain")+"_corrected"])
                require(int(r["dst_read_B"]) == 16*touched and int(r["dst_write_B"]) == 16*(m+touched),
                        f"{name} {label} traffic {r['dst_read_B']}/{r['dst_write_B']} for {m}+{touched}")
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
    require(len(inputs) == 12, "ragged roster")
    if args.smoke:
        inputs = {k: v for k, v in inputs.items() if int(v[1]["m"]) <= 625}
        require(len(inputs) == 3, "smoke roster")
    if args.offline:
        saved = row_compact.read(path)
        counts = {(r["case"], r["phase"], r["method"]): r for r in saved}
        require(len(counts) == len(saved), "duplicate record")
    else:
        counts, _, _ = measure(inputs, methods=METHODS, replay=False, experiment="ragged",
                               roster=METHODS, layout=shape)
    verify(inputs, counts)
    if not args.smoke:
        output(path, counts.values(), args.check)
    print("verified", len(inputs), "inputs,", len(counts)//2, "products per boot order")


if __name__ == "__main__":
    main()
