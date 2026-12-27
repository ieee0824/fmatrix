"""Two independent boots per method for the signed pair-substitution ARM1176 experiment."""
from argparse import ArgumentParser

from armprobe.report import require
import row_compact
import row_recut
from row_order import output
from row_states_arm import Samples, measure, summarize


ROOT = row_recut.ROOT/"arm"
METHODS = row_recut.NAMES
PAIRS = row_recut.PRIMARY.split()


def jobs(write, large=False):
    return {k: (None, r) for k, r in row_recut.archive(write).items()
            if (int(r["m"]) == 4099) == large}


def shape(method, items):
    r = items[1]
    left, work = row_recut.costs(r)[method]
    rules = int(r.get(method+"_rules", -1))
    width = row_recut.FIXED.get(method, 0) if rules >= 0 else 0
    return left, 2*work if method == "dense" else work, int(rules >= 0), width, max(0, rules)


def verify(inputs, counts):
    require(len(counts) == len(inputs)*len(METHODS)*2, "ARM recut roster")
    for case, items in inputs.items():
        p = items[1]
        m, k = int(p["m"]), int(p["k"])
        for label in METHODS:
            left, work, route, width, rules = shape(label, items)
            for phase in ("setup", "full"):
                r = counts[case, phase, label]
                for key, v in (("m",m), ("k",k), ("left_B",left), ("work_B",work)):
                    require(int(r[key])==v, f"{case} {phase} {label} {key}: {r[key]} != {v}")
                require(int(r["insns"])>0 and (int(r["allocated_B"])>=left if phase=="setup"
                        else int(r["allocated_B"])==0), "ARM recut allocation")
            if label in METHODS[6:]:
                n = int(p[label+"_reads"]) + 2*rules if route else ((k+7)//8)*m
                require(int(r["work_read_B"])>=8*n, f"{case} {label} missing reads")
                require(int(r["dst_read_B"])==0 and int(r["dst_write_B"])==16*m,
                        f"{case} {label} invalid output traffic")


def main():
    ap = ArgumentParser(description=__doc__)
    ap.add_argument("--check", action="store_true")
    ap.add_argument("--offline", action="store_true")
    ap.add_argument("--large", action="store_true", help="counters only for all 4099-row cases")
    ap.add_argument("--smoke", action="store_true", help="short verification, no tracked outputs")
    ap.add_argument("--no-replay", action="store_true", help="two-boot correctness check, no tracked outputs")
    args = ap.parse_args()
    require(not (args.offline and (args.smoke or args.no_replay)), "smoke checks use QEMU")
    inputs = jobs(not args.offline, args.large)
    require(len(inputs) == (12 if args.large else 48), "ARM input set")
    if args.smoke:
        inputs = {k: v for k, v in inputs.items() if k in {
            "states-nursery-128-sorted-plain", "states-mushroom-256-shuffle-mixed",
            "states-tic-512-shuffle-plain", "states-connect-512-shuffle-mixed",
            "coltree-4099-random64", "coltree-4099-opposite"}}
        require(len(inputs)==(2 if args.large else 4), "smoke roster")
    archive = ROOT/"samples.csv.gz"
    path = ROOT/("large.csv" if args.large else "counts.csv")
    if args.offline:
        saved = row_compact.read(path)
        counts = {(r["case"], r["phase"], r["method"]): r for r in saved}
        require(len(saved) == len(counts), "duplicate sample")
        if not args.large:
            seen = row_compact.read(ROOT/"traces.csv")
            lines = Samples(inputs, METHODS)
            lines.load(archive)
    else:
        counts, seen, lines = measure(inputs, methods=METHODS, replay=not (args.large or args.no_replay),
                                      experiment="recut", roster=METHODS, layout=shape)
    verify(inputs, counts)
    if args.no_replay:
        print("verified counters", len(counts))
        return
    if not args.smoke:
        output(path, counts.values(), args.check)
    if args.large:
        print("verified", len(inputs), "large inputs,", len(counts)//2, "products per boot")
        return
    policies, ratios = summarize(inputs, counts, seen, lines, PAIRS)
    if not args.smoke:
        output(ROOT/"traces.csv", seen, args.check)
        if not args.offline:
            lines.save(archive, args.check)
        output(ROOT/"policies.csv", policies, args.check)
        output(ROOT/"differences.csv", ratios, args.check)
    print("verified", len(inputs), "inputs,", len(counts)//2, "products per boot,", lines.count, "cache replays")


if __name__ == "__main__":
    main()
