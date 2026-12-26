"""Time three straight-line schedules and paired controls on frozen and fresh 16-of-22 inputs."""
from argparse import ArgumentParser

from armprobe.report import require
import factor_inputs
import row_compact
import row_join
import row_match
from row_order import output
import row_recovery

ROOT = row_join.ROOT.parent/"emit"
SIZES = (31, 63, 255, 1025, 4099, 6145, 16381, 65537)
SOURCE = {"pairfixed": "fixed18", "pairlookup": "lookup17", "pair18": "join18",
          "pair17": "overlay17", "chain17": "overlay17", "star17": "overlay17"}
NAMES = ("dense", "direct16", "slimdense", "short2", "fixed18", "lookup17", "join18", "overlay17", *SOURCE)
SETUP = NAMES[2:]
PAIRS = [(a, b) for i, a in enumerate(NAMES) if i >= 3 for b in NAMES[:i]]


def roster():
    for m in SIZES:
        for j, family in enumerate(("diffuse", "pool")):
            yield m, family, 202701070000+4*m+j


def generate():
    return row_join.generate(roster, "emit")


def archive(write=False):
    refs = row_join.archive(write)
    records = row_compact.read(ROOT/"inputs.csv")
    if write and any(not (row_match.FIXTURES/(r["case"]+".pmm1")).is_file() for r in records):
        output(ROOT/"inputs.csv", generate(), True)
    for (m, family, seed), r in zip(roster(), records, strict=True):
        name = f"emit-{family}-{m}"
        require((r["case"], r["suite"], int(r["seed"]), int(r["m"])) == (name, family, seed, m)
                and (r["k"], r["n"], r["degree"], r["live"]) == ("128", "4", "16", "22")
                and 0 < int(r["distinct"]) <= min(m, 64 if family == "pool" else 74613), "bad metadata")
        if write:
            factor_inputs.check((row_match.FIXTURES/(name+".pmm1")).read_bytes(), r)
        refs[name] = r
    require(len(refs) == len({r["inputs"] for r in refs.values()}) == 40, "emit roster")
    return refs


def cap(method, r):
    key = method.removeprefix("setup-")
    return row_join.cap("setup-"+SOURCE.get(key, key), r)


def check_plans(refs, actual, setup=False):
    require(refs.keys() == actual.keys() and len(actual) == 40, "emit roster")
    for name, r in refs.items():
        base = row_join.costs(r)
        want = {label: base[SOURCE.get(label, label)] for label in NAMES}
        if setup:
            want = {"setup-"+m: want[m] for m in SETUP}
        require(actual[name] == want, f"{name}: changed triple representation {actual[name]} vs {want}")


class Pack:
    NAMES = tuple("setup-"+m for m in SETUP)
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
        output(ROOT/"inputs.csv", generate(), args.check)
        print("verified", len(archive(True)), "emission cases")
    else:
        pairs = [(a, b) for a, b in PAIRS if b in SETUP]
        output(ROOT/"recovery.csv", row_recovery.recovery("row-emit", "row-emit-pack",
                                                         archive(), pairs), args.check)
