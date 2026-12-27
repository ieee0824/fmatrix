"""Signed 8-byte half tables. Coefficients are counted once per plan."""
from argparse import ArgumentParser
from armprobe.report import require
from row_order import output
import row_gpr
import row_pivot
import row_recovery
import row_union
from row_wrap import methods

ROOT = row_union.ROOT.parent/"rounded"
NEW = methods("linear", "round", "rdm", "twins", "ring")
NAMES = ("dense", "direct16", "shape4", "slimdense", *methods("pivot", "inv"), *NEW)
SETUP = tuple(m for m in NAMES[2:] if not m.startswith("round"))
PAIRS = [(a, b) for i, a in enumerate(NAMES) if a in NEW for b in NAMES[:i]]
# Also compare the three reference table sizes to one another.
PAIRS += [(a, b) for a in methods("pivot", "inv") for b in NAMES[:NAMES.index(a)]]
archive = row_union.archive


def signs(m):
    g = int(m[-1])
    s = g-1
    if m.startswith("linear"):
        return 0
    if m.startswith("twins"):
        return (8 if s == 2 else 16) << (2*s)
    if m.startswith("ring"):
        return 2*((1 << (2*s))+(3 if s == 2 else 7))
    return 8 << s


def costs(r):
    ref = row_gpr.costs(r)
    result = {m: ref[m] for m in NAMES if m not in NEW}
    for m in NEW:
        # Half6 has exactly the same entry count, with six-byte entries.
        count, _ = row_pivot.capacity(int(r["live"]), "half"+m[-1])
        result[m] = (4*int(r["m"])+int(r["live"])+signs(m), 8*count)
    return result


def check_plans(refs, actual, setup=False):
    require(refs.keys() == actual.keys() and len(actual) == 36, "rounded roster")
    for name, r in refs.items():
        wanted = costs(r)
        if setup:
            wanted = {"setup-"+m: wanted[m] for m in SETUP}
        require(actual[name] == wanted, f"{name}: unexpected coefficient storage {actual[name]} vs {wanted}")


class Pack:
    NAMES = tuple("setup-"+m for m in SETUP)
    PAIRS = [("setup-"+a, "setup-"+b) for a, b in PAIRS if a in SETUP and b in SETUP]

    @staticmethod
    def check_plans(refs, actual):
        check_plans(refs, actual, True)


if __name__ == "__main__":
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true")
    args = parser.parse_args()
    pairs = [(a, b) for a, b in PAIRS if a in SETUP and b in SETUP]
    output(ROOT/"recovery.csv", row_recovery.recovery("row-rounded", "row-rounded-pack", archive(), pairs), args.check)
