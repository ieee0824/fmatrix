"""Separate the cost of storing 17 to 24 bits from constructing and reading the two indices."""
from argparse import ArgumentParser

from armprobe.report import require
import row_holes
from row_holes import cap
from row_order import output
import row_recovery

ROOT = row_holes.ROOT.parent/"width"
# width, physical entries including padding, selector bytes, native 6-byte read guard.
LAYOUTS = {
    "wide24": (24, 856, 0, 0), "wide20": (20, 856, 0, 0), "wide19": (19, 856, 0, 0),
    "fixed18": (18, 848, 0, 0),
    "class17": (17, 836, 114, 0), "first17": (17, 836, 72, 0),
    "go17": (17, 836, 918, 0), "orbit17": (17, 836, 918, 4),
    "scale7": (17, 1006, 459*4, 4), "scale6": (17, 1006, 918*4, 4),
    "block17": (17, 836, 1995, 4), "lookup17": (17, 836, 15652, 4),
}
BASE = ("dense", "direct16", "slimdense", "short2", "hole8", "hole6")
NAMES = (*BASE, *(name+suffix for name in LAYOUTS for suffix in ("", "x6")))
SETUP = ("slimdense", "short2", "hole8", *(k for k in LAYOUTS if k != "go17"))
PAIRS = [(a, b) for i, a in enumerate(NAMES) if i >= 3 for b in NAMES[:i]]


def archive(write=False):
    rows = {k: r for k, r in row_holes.archive(write).items() if int(r["live"]) == 22}
    require(tuple(rows) == tuple(f"omit6-{m}" for m in row_holes.SIZES), "wrong width roster")
    return rows


def costs(r, arm=False):
    require(int(r["live"]) == 22, "wrong union count")
    m = int(r["m"])
    original = row_holes.costs(r, arm=arm)
    ans = {k: original[k] for k in BASE}
    for label, (width, count, extra, pad) in LAYOUTS.items():
        left = (m*width+7)//8+22+2*count+extra
        ans[label] = left, 8*count
        ans[label+"x6"] = left, 6*count+pad
    return ans


def check_plans(refs, actual, setup=False):
    require(refs.keys() == actual.keys() and len(actual) == 7, "width roster")
    for name, r in refs.items():
        want = costs(r)
        if setup:
            want = {"setup-"+m: want[m] for m in SETUP}
        require(actual[name] == want, f"{name}: width layout {actual[name]} vs {want}")


def recipe(label):
    base = label.removesuffix("x6")
    return {"hole6": "hole8", "go17": "orbit17"}.get(base, base)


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
    pairs = [(a, b) for a, b in PAIRS if b not in BASE[:2]]
    output(ROOT/"recovery.csv", row_recovery.recovery("row-width", "row-width-pack",
                                                      archive(), pairs, recipe), args.check)
