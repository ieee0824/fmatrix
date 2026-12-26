"""Two independent boots per method for the row repair ARM1176 experiment."""
from argparse import ArgumentParser

from armprobe.report import require
import row_compact
import row_suffix
from row_order import output
from row_states_arm import Samples, measure, summarize


ROOT = row_suffix.ROOT/"arm"
METHODS = row_suffix.NAMES
PAIRS = row_suffix.PRIMARY.split()


def jobs(write, large=False):
    source = row_suffix.archive(write)
    if large:
        # Keep the sum of all dense input images in a boot below the guest limit.
        styles = {65536: ("special", "noise1024", "noise64", "noise8", "cluster8"), 131101: ("noise4", "random")}
        return {k: (None, r) for k, r in source.items() if r["suite"] in styles.get(int(r["m"]), ())}
    return {k: (None, r) for k, r in source.items() if int(r["m"]) <= 4099}


def shape(label, items):
    r = items[1]
    left, work = row_suffix.costs(r)[label]
    fixups = int(r["fixups"]) if label.endswith("16") and work == 2080 else 0
    patches = int(r["patches"]) if work == 2080 else 0
    markers = int(r["markers"]) if label.startswith(("gap", "all")) and patches else 0
    return left, work, fixups, patches, markers


def verify(inputs, counts):
    require(len(counts) == len(inputs)*len(METHODS)*2, "ARM suffix roster")
    for case, items in inputs.items():
        m, d = int(items[1]["m"]), int(items[1]["degree"])
        for label in METHODS:
            left, work, fixups, patches, _ = shape(label, items)
            for phase in ("setup", "full"):
                r = counts[case, phase, label]
                added = patches if label.startswith(("add", "gap", "all")) else 0
                read = 0 if phase == "setup" else 16*(fixups+added)
                written = 0 if phase == "setup" else 16*(m+patches+fixups)
                for k, v in (("m", m), ("k", 128), ("left_B", left), ("work_B", work),
                             ("dst_read_B", read), ("dst_write_B", written)):
                    require(int(r[k]) == v, f"{case} {phase} {label} {k}: {r[k]} != {v}")
                require(int(r["insns"]) > 0 and (int(r["allocated_B"]) >= left if phase == "setup"
                        else int(r["allocated_B"]) == 0), "ARM suffix allocation")
            reads = int(r["work_read_B"])
            if work == 2080:
                require(reads >= 16*m, f"{case} {label} missing table reads {reads}")
            else:
                require(reads == 8*m*(d if label == "slots" else 5), f"{case} {label} padded reads {reads}")


def main():
    ap = ArgumentParser(description=__doc__)
    ap.add_argument("--check", action="store_true")
    ap.add_argument("--offline", action="store_true")
    ap.add_argument("--large", action="store_true", help="counters only for seven long cases")
    ap.add_argument("--smoke", action="store_true", help="short verification, no tracked outputs")
    ap.add_argument("--no-replay", action="store_true", help="two-boot correctness check, no tracked outputs")
    args = ap.parse_args()
    require(not (args.offline and (args.smoke or args.no_replay)), "smoke checks use QEMU")
    inputs = jobs(not args.offline, args.large)
    require(len(inputs) == (7 if args.large else 24), "ARM input set")
    if args.smoke:
        inputs = {k: v for k, v in inputs.items() if int(v[1]["m"]) == (65536 if args.large else 1027)
                  and v[1]["suite"] in ("special", "noise1024", "noise64", "noise8", "random")}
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
                                      experiment="suffix", roster=METHODS, layout=shape)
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
