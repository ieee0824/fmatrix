"""Compare whole-row and one-exchange repairs at fixed exception budgets."""
from argparse import ArgumentParser

from armprobe.report import require
import factor_inputs
import row_compact
import row_match
from row_order import output
import row_projection
import row_recovery
import row_repair_cases as cases
import row_union

ROOT = row_projection.ROOT.parent/"repair"
NAMES = ("dense", "direct16", "slimdense", "degree3", "separate", "rewrite", "repair", "repairbits")
SETUP = NAMES[2:]
PAIRS = [(a, b) for i, a in enumerate(NAMES) if i >= 3 for b in NAMES[:i]]


def archive(write=False):
    records = row_compact.read(ROOT/"inputs.csv")
    if write and any(not (row_match.FIXTURES/(r["case"]+".pmm1")).is_file() for r in records):
        output(ROOT/"inputs.csv", cases.generate(), True)
    refs = {}
    for (m, family, kind), r in zip(cases.roster(), records, strict=True):
        name = f"repair-{family}-{kind}-{m}"
        require((r["case"], r["suite"], int(r["seed"]), int(r["m"])) ==
                (name, family+"-"+kind, cases.seed(m, family, kind), m)
                and (r["k"], r["n"], r["degree"]) == ("128", "4", "16")
                and (int(r["live"]), int(r["normal_q"])) == row_projection.FAMILIES[family], "metadata")
        changed = {"clean": 0, "dirty": 8, "near": m//16, "mixed": m//8}[kind]
        require(int(r["changed"]) == changed and
                int(r["resampled"]) == ((changed+3)//4 if kind == "mixed" else 0), "exception count")
        if write:
            factor_inputs.check((row_match.FIXTURES/(name+".pmm1")).read_bytes(), r)
        refs[name] = r
    require(len(refs) == len({r["inputs"] for r in records}) == len({r["seed"] for r in records}) == 64,
            "repair roster")
    return refs


def cap(method, r):
    m = int(r["m"])
    if method == "setup-slimdense":
        estimate = m*96+(128 << 10)
    elif method == "setup-degree3":
        estimate = m*16+(128 << 10)
    else:
        estimate = m*64+(256 << 10)
    return max(1, min(2048, (24 << 20)//estimate))


def controls(r):
    m, n = int(r["m"]), int(r["live"])
    stride = 16*((n+15)//16)
    return dict(dense=(m*128, 512), direct16=(16*m, 0), slimdense=(m*stride+n, 4*(stride+n)),
                degree3=((4 if n <= 32 else 5)*m+n, 8*row_union.entries(n-1, 3)))


def price(r, prefix, *, compact=False, rewrite=False):
    if r[prefix+"status"] != "ok":
        return controls(r)["degree3"]
    m = int(r["m"])
    q, t, swaps, full, gaps = (int(r[prefix+x]) for x in ("q", "terms", "swaps", "rewrites", "gaps"))
    require(0 < q <= 32 and swaps+full <= m//4 and int(r[prefix+"check_bits"]) <= 64, "invalid plan")
    body = (m*q+7)//8 if compact else 4*m
    patches = 20*full+(20*swaps if rewrite else 4*(gaps+swaps))
    return body+4*t+2*(q+2)+patches, 8*row_union.entries(q, 3)


def costs(r):
    return dict(controls(r), separate=price(r, "single_"), rewrite=price(r, "common_", rewrite=True),
                repair=price(r, "common_"), repairbits=price(r, "common_", compact=True))


def check_plans(refs, actual, setup=False):
    require(refs.keys() == actual.keys() and len(actual) == 64, "repair roster")
    for name, r in refs.items():
        wanted = costs(r)
        if setup:
            wanted = {"setup-"+m: wanted[m] for m in SETUP}
        require(actual[name] == wanted, f"{name}: unexpected patch or chart size {actual[name]} vs {wanted}")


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
        print("verified", len(archive(True)), "repair profiles")
    else:
        pairs = [(a, b) for a, b in PAIRS if b in SETUP]
        output(ROOT/"recovery.csv", row_recovery.recovery("row-repair", "row-repair-pack",
                                                         archive(), pairs), args.check)
