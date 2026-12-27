"""Check borrowed output tables and unchanged mathematical products on the ARM1176 guest."""
from argparse import ArgumentParser
from armprobe.report import require
import row_compact
import row_inside as family
from row_order import output
from row_states_arm import measure

ROOT = family.ROOT/"arm"
METHODS = family.NAMES


def take(r):
    return r["source"] in ("nursery", "car", "balance", "tic", "mushroom", "connect") and r["suite"] != "prefix"


def shape(method, items):
    p = items[1]
    left, work = family.costs(p)[method]
    encoded, size = 0, 0
    if method in METHODS[3:]:
        key = family.predictor(method)
        encoded = int(p[key+"_encoded"])
        if encoded:
            q, m = int(p[key+"_span"]), int(p["m"])
            size = q+(m+q-1)//q
    return left, 2*work if method == "dense" else work, encoded, size, 0


def verify(inputs, counts):
    require(len(counts) == 2*len(inputs)*len(METHODS), "inside counter roster")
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
                        "inside allocation")
            if label in METHODS[3:]:
                key = family.predictor(label)
                touched = int(p[key+"_corrected"])
                if not route or label in family.CONTROLS:
                    require(int(r["dst_read_B"])==16*touched and int(r["dst_write_B"])==16*(m+touched),
                            f"{name} {label} baseline output traffic")
                    continue
                require(work==0 and int(r["work_read_B"])==0 and int(r["work_write_B"])==0,
                        f"{name} {label} external table")
                q=int(p[key+"_span"])
                require(int(r["dst_write_B"]) >= 16*(m+touched)+8*(q+(m+q-1)//q) and
                        int(r["dst_read_B"]) >= 8*m+16*touched, f"{name} {label} missing table traffic")
                if label not in family.MODES:
                    old=counts[name,"full",key]
                    for part in ("read_B","write_B"):
                        expected=int(old["dst_"+part])+int(old["work_"+part])
                        require(int(r["dst_"+part])==expected, f"{name} {label} {part} {r['dst_'+part]} != {expected}")


def main():
    ap = ArgumentParser(description=__doc__)
    ap.add_argument("--check", action="store_true")
    ap.add_argument("--offline", action="store_true")
    ap.add_argument("--smoke", action="store_true")
    args = ap.parse_args()
    require(not (args.smoke and (args.check or args.offline)), "smoke checks use QEMU only")
    path = ROOT/"counts.csv"
    inputs = {k: (None, r) for k, r in family.archive(not args.offline).items() if take(r)}
    require(len(inputs) == 18, "inside roster")
    if args.smoke:
        inputs = {k: v for k, v in inputs.items() if v[1]["source"] == "connect"}
        require(len(inputs) == 3, "smoke roster")
    if args.offline:
        saved = row_compact.read(path)
        counts = {(r["case"], r["phase"], r["method"]): r for r in saved}
        require(len(counts) == len(saved), "duplicate record")
    else:
        counts, _, _ = measure(inputs, methods=METHODS, replay=False, experiment="inside",
                               roster=METHODS, layout=shape)
    verify(inputs, counts)
    if not args.smoke:
        output(path, counts.values(), args.check)
    print("verified", len(inputs), "inputs,", len(counts)//2, "products per boot order")


if __name__ == "__main__":
    main()
