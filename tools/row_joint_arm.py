"""Two independent boots per method for the shared-pair ARM1176 experiment."""
from argparse import ArgumentParser

from armprobe.report import require
import row_compact
import row_joint
from row_order import output
from row_states_arm import Samples, measure, summarize


ROOT = row_joint.ROOT/"arm"
METHODS = ("direct16", "quota5", "natural", "separate", "joint", "twobias", "holes", "scalar", "ring")
PAIRS = ("holes/direct16 holes/quota5 holes/natural holes/twobias holes/joint holes/scalar "
         "joint/separate joint/natural twobias/separate ring/holes ring/direct16").split()


def jobs(write, large=False):
    source = row_joint.archive(write)
    if large:
        return {k: (None, r) for k, r in source.items()
                if int(r["m"]) > 4099 and r["style"] in ("mixed", "rare")}
    return {k: (None, r) for k, r in source.items() if int(r["m"]) <= 4099}


def shape(label, items):
    r = items[1]
    left, work = row_joint.costs(r)[label]
    key = ("separate" if label in ("separate", "twobias") else
           "natural" if label == "natural" else "joint")
    patches = int(r[key+"_errors"]) if work and label != "quota5" else 0
    return left, work, patches, 0, 0


def verify(inputs, counts):
    require(len(counts) == len(inputs)*len(METHODS)*2, "ARM joint roster")
    for case, items in inputs.items():
        m = int(items[1]["m"])
        for label in METHODS:
            left, work, patches = shape(label, items)[:3]
            for phase in ("setup", "full"):
                r = counts[case, phase, label]
                written = 0 if phase == "setup" else 16*(m+patches)
                for k, v in (("m", m), ("k", 128), ("left_B", left), ("work_B", work),
                             ("dst_read_B", 0), ("dst_write_B", written)):
                    require(int(r[k]) == v, f"{case} {phase} {label} {k}: {r[k]} != {v}")
                require(int(r["insns"]) > 0 and (int(r["allocated_B"]) >= left if phase == "setup"
                        else int(r["allocated_B"]) == 0), "ARM joint allocation")
            # Native and scalar variants both overwrite patched rows after
            # the two lookups. Ignore unrelated accesses to the left plan.
            if label != "quota5":
                reads = int(r["work_read_B"])
                require(reads == (16*m if work else 0), f"{case} {label} table reads {reads}")


def main():
    ap = ArgumentParser(description=__doc__)
    ap.add_argument("--check", action="store_true")
    ap.add_argument("--offline", action="store_true")
    ap.add_argument("--large", action="store_true", help="counters only for the 8 long mixed/rare cases")
    ap.add_argument("--smoke", action="store_true", help="short verification, no tracked outputs")
    ap.add_argument("--no-replay", action="store_true", help="two-boot correctness check, no tracked outputs")
    args = ap.parse_args()
    require(not (args.offline and (args.smoke or args.no_replay)), "smoke checks use QEMU")
    inputs = jobs(not args.offline, args.large)
    require(len(inputs) == (8 if args.large else 24), "ARM input set")
    if args.smoke:
        inputs = {k: v for k, v in inputs.items() if int(v[1]["m"]) == (7371 if args.large else 259)
                  and v[1]["style"] in ("plain", "mixed", "rare", "random")}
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
                                      experiment="joint", roster=METHODS, layout=shape)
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
