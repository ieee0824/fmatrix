"""Two independent boots per method for the signed column-tree ARM1176 experiment."""
from argparse import ArgumentParser

from armprobe.report import require
import row_compact
import row_coltree
from row_order import output
from row_states_arm import Samples, measure, summarize


ROOT = row_coltree.ROOT/"arm"
METHODS = row_coltree.NAMES
PAIRS = row_coltree.PRIMARY.split()


def jobs(write, large=False):
    source = row_coltree.archive(write)
    if large:
        return {k: (None, r) for k, r in source.items() if int(r["m"]) == 4099 or
                (int(r["m"]) == 83456 and r["suite"] in ("opposite", "blocks", "pairs", "random64"))}
    return {k: (None, r) for k, r in source.items() if int(r["m"]) <= 512}


def shape(label, items):
    r = items[1]
    left, work = row_coltree.costs(r)[label]
    route = int(r[label]) if label in METHODS[6:] else 0
    return left, 2*work if label == "dense" else work, route, int(label[-1]) if route else 0, 0


def verify(inputs, counts):
    require(len(counts) == len(inputs)*len(METHODS)*2, "ARM cut roster")
    for case, items in inputs.items():
        m = int(items[1]["m"])
        for label in METHODS:
            left, work, route, width, _ = shape(label, items)
            for phase in ("setup", "full"):
                r = counts[case, phase, label]
                for k, v in (("m", m), ("k", 128), ("left_B", left), ("work_B", work)):
                    require(int(r[k]) == v, f"{case} {phase} {label} {k}: {r[k]} != {v}")
                require(int(r["insns"]) > 0 and (int(r["allocated_B"]) >= left if phase == "setup"
                        else int(r["allocated_B"]) == 0), "ARM cut allocation")
            if label in METHODS[4:]:
                expected = 8*m*(width if route else 32 if label == "lut4" else 16)
                require(int(r['work_read_B']) >= expected, f"{case} {label} missing reads")
                require(int(r["dst_read_B"]) == 0 and int(r["dst_write_B"]) == 16*m,
                        f"{case} {label} invalid output traffic")


def main():
    ap = ArgumentParser(description=__doc__)
    ap.add_argument("--check", action="store_true")
    ap.add_argument("--offline", action="store_true")
    ap.add_argument("--large", action="store_true", help="counters only for all 4099-row cases plus four 83456-row ones")
    ap.add_argument("--smoke", action="store_true", help="short verification, no tracked outputs")
    ap.add_argument("--no-replay", action="store_true", help="two-boot correctness check, no tracked outputs")
    args = ap.parse_args()
    require(not (args.offline and (args.smoke or args.no_replay)), "smoke checks use QEMU")
    inputs = jobs(not args.offline, args.large)
    require(len(inputs) == (16 if args.large else 24), "ARM input set")
    if args.smoke:
        inputs = {k: v for k, v in inputs.items() if int(v[1]["m"]) == (4099 if args.large else 259)
                  and v[1]["suite"] in ("path", "tree", "rescue", "random64", "blocks", "pairs")}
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
                                      experiment="cuts", roster=METHODS, layout=shape)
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
