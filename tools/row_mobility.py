"""Price moving a point across three tables independently of the timed Go plans."""
from argparse import ArgumentParser

from armprobe.report import require
import factor_inputs
import row_compact
import row_match
from row_order import output
import row_projection
import row_recovery
import row_transfer_cases as cases
import row_repair
import row_union

ROOT = row_projection.ROOT.parent/"mobility"
NAMES = ("dense", "direct16", "slimdense", "degree3", "degree4", "degree5", "vecbits",
         "observed", "grouped", "nomove", "transfer", "trimmed")
SETUP = NAMES[2:]
PAIRS = [(a, b) for i, a in enumerate(NAMES) if i >= 3 for b in NAMES[:i]]


def inputs(write=False):
    records = row_compact.read(ROOT/"inputs.csv")
    if write and any(not (row_match.FIXTURES/(r["case"]+".pmm1")).is_file() for r in records):
        output(ROOT/"inputs.csv", cases.generate(), True)
    refs = row_repair.archive(write)
    for (m, fam, style, seed), r in zip(cases.roster(), records, strict=True):
        name = f"transfer-{fam}-{style}-{m}"
        require((r["case"], r["suite"], int(r["seed"]), int(r["m"])) ==
                (name, fam+"-"+style, seed, m) and (r["k"], r["n"], r["degree"]) == ("128", "4", "16")
                and int(r["live"]) == row_projection.FAMILIES[fam][0], "mobility metadata")
        if write:
            factor_inputs.check((row_match.FIXTURES/(name+".pmm1")).read_bytes(), r)
        refs[name] = r
    require(len(refs) == len({r["inputs"] for r in refs.values()}) ==
            len({r["seed"] for r in refs.values()}) == 88, "mobility roster")
    return refs


def archive(write=False):
    refs = inputs(write)
    for r, extra in zip(refs.values(), row_compact.read(ROOT/"profiles.csv"), strict=True):
        require(r["case"] == extra["case"] and
                all(0 <= int(extra[k]) <= int(r["m"]) for k in ("transfer_full", "nomove_full"))
                and 0 <= int(extra["moved"]) <= int(r["m"])-int(extra["transfer_full"]), "mobility profile")
        r.update(extra)
    return refs


def cap(method, r):
    if method == "setup-slimdense" or method.startswith("setup-degree"):
        return row_repair.cap("setup-slimdense" if method == "setup-slimdense" else "setup-degree3", r)
    return max(1, min(2048, (24 << 20)//(64*int(r["m"])+(1 << 20))))


def costs(r):
    base = row_repair.controls(r)
    m, n = int(r["m"]), int(r["live"])
    for g in (4, 5):
        base["degree"+str(g)] = (base["degree3"][0], 8*row_union.entries(n-1, g))
    base["vecbits"] = row_repair.price(r, "fit_", compact=True)
    for label in NAMES[7:]:
        count = int(r["nomove_full"] if label == "nomove" else r["transfer_full"]
                    if label in ("transfer", "trimmed") else 0)
        if label != "observed" and (r["route"] == "decline" or count > m//4):
            base[label] = base["degree3"]
            continue
        width, temp, cols = (int(r[label+"_"+k]) for k in ("width", "temp", "cols"))
        entries = sum(int(r[label+"_n"+str(j)]) for j in range(3))
        base[label] = ((m*width+7)//8+cols+2*entries+20*count, 8*(entries+temp))
    return base


def check_plans(refs, actual, setup=False):
    require(refs.keys() == actual.keys() and len(actual) == 88, "mobility roster")
    for name, r in refs.items():
        wanted = costs(r)
        if setup:
            wanted = {"setup-"+m: wanted[m] for m in SETUP}
        require(actual[name] == wanted, f"{name}: unexpected subset size {actual[name]} vs {wanted}")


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
        output(ROOT/"inputs.csv", cases.generate(), args.check)
        output(ROOT/"profiles.csv", map(cases.describe, inputs(True).values()), args.check)
        print("verified", len(archive()), "subset profiles")
    else:
        pairs = [(a, b) for a, b in PAIRS if b in SETUP]
        output(ROOT/"recovery.csv", row_recovery.recovery("row-mobility", "row-mobility-pack",
                                                         archive(), pairs), args.check)
