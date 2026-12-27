"""Account for every live half-table, correction group and packed pair in the phase kernels."""
from argparse import ArgumentParser

from armprobe.report import require
from exploration.rivals.fourth.table import check as theory
import row_compact
import row_fresh
import row_match
from row_order import output
import row_recovery
import row_used

ROOT = row_fresh.ROOT.parent/"phases"
NEW = ("resident6", "stream6", "plane6", "five6", "queue6", "active6")
NAMES = ("dense", "direct16", "shape4", "win6", "stride5", "rank6", "rank5", "used5", *NEW)
SETUP = NAMES[2:]
ARM = (*SETUP, "direct16", "dense")
PAIRS = [(a, b) for i, a in enumerate(NAMES) if a in NEW for b in NAMES[:i]]


def anchors(raw, m):
    result = set()
    for i in range(64, 64+128*m, 128):
        cols = [j for j, x in enumerate(raw[i:i+128]) if x]
        first, = [v for j, v in enumerate(cols) if (v-cols[j-1]) % 128 >= 105]
        result.add(first)
    return result


def profile(xs):
    (ops, stages, centers, tails), cfg = theory.choose(xs)
    groups, _ = theory.layout(xs, cfg)
    active = sum(bool(ts) for ts in groups)
    pairs = sum(bool(ts or groups[i-1]) for i, ts in enumerate(groups)) + (active == 14)
    regions = pairs + sum(len(theory.G(i, ts)) for i, ts in enumerate(groups))
    require(ops <= 9515 and (len(xs) > 5 or ops <= 2954), "active setup bound")
    # Each table starts by writing two entries. All later entries in
    # the group read exactly six bytes from a preceding pair. P uses
    # two more 8-byte reads, once per active center pair, before splitting.
    reads = 6*(centers+tails-2*regions)+16*active
    return dict(starts=len(xs), config=cfg, active_sections=active, stages=stages, center_slots=centers,
                outer_slots=tails, groups=regions, preparation=ops, initial_read_B=reads)


def inventory():
    memo = {}
    for name, row in row_fresh.archive(True).items():
        xs = frozenset(anchors((row_match.FIXTURES/(name+".pmm1")).read_bytes(), int(row["m"])))
        if xs not in memo:
            memo[xs] = profile(xs)
        yield {**row, **memo[xs]}


def archive(write=False):
    base = row_fresh.archive(write)
    rows = row_compact.read(ROOT/"inputs.csv")
    for r, entry in zip(base.values(), rows, strict=True):
        require(all(entry[k] == v for k, v in r.items()), "changed local input")
        require(0 < int(entry["stages"]) <= 16 and 0 < int(entry["starts"]) <= 128, "phase counts")
    return {r["case"]: r for r in rows}


def costs(r):
    m = int(r["m"])
    ref = row_used.costs(r)
    layout = {a: ref[a] for a in NAMES if a not in NEW}
    for a in NEW:
        layout[a] = (4*m+17*(a == "active6"), 54144 if a == "resident6" else 6144)
    return layout


def initial_reads(method, row):
    if method == "active6":
        return int(row["initial_read_B"])
    require(method in NEW, "no phase kernel")
    resident = method == "resident6"
    centers, tails = (4096, 4928) if resident else (4352, 5056)
    # Every section has one right-only group and one per possible
    # starting point on its left, seven on short/regular sections.
    centers_built = 14 if resident else 15
    regions = centers_built + 14 + (12*7+2*6 if resident else 10*7+4*6)
    return 6*(centers+tails-2*regions)+16*14


def check_plans(refs, actual, setup=False):
    require(refs.keys() == actual.keys() and len(actual) == 40, "phase roster")
    for name, r in refs.items():
        expected = costs(r)
        if setup:
            expected = {"setup-"+k: expected[k] for k in SETUP}
        require(actual[name] == expected, name+": different signed layout")


class Pack:
    NAMES = tuple("setup-"+a for a in SETUP)
    PAIRS = [("setup-"+a, "setup-"+b) for a, b in PAIRS if b in SETUP]

    @staticmethod
    def check_plans(refs, actual):
        check_plans(refs, actual, True)


if __name__ == "__main__":
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--prepare", action="store_true")
    parser.add_argument("--check", action="store_true")
    args = parser.parse_args()
    if args.prepare:
        output(ROOT/"inputs.csv", inventory(), args.check)
    else:
        pairs = [(a, b) for a, b in PAIRS if b in SETUP]
        rows = row_recovery.recovery("row-phases", "row-phase-pack", archive(), pairs)
        output(ROOT/"recovery.csv", rows, args.check)
