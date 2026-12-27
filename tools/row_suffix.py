"""Compare indexed overwrites and forward gaps on the identical support family."""
from argparse import ArgumentParser

from armprobe.report import require
import factor_inputs
import row_code16 as base
import row_compact
import row_match
from row_order import output
import row_recovery

ROOT = base.ROOT/"suffix"
SIZES = (1027, 4099, 65536, 131101)
STYLES = ("all", "special", "pairs", "noise1024", "noise256", "noise64", "noise16", "noise8",
          "cluster8", "noise4", "noise3", "random")
NAMES = ("slots", "wide5", "side16", "byte24", "nine16", "nine24",
         "add16", "add24", "gap16", "gap24", "all16", "all24")
PAIRS = [(a, b) for i, a in enumerate(NAMES) if i >= 1 for b in NAMES[:i]]
PRIMARY = """nine16/side16 nine24/byte24 add16/nine16 add24/nine24 gap16/add16 gap24/add24
    gap16/side16 gap24/byte24 gap16/slots gap24/slots gap24/gap16 gap24/wide5 gap16/wide5
    all16/gap16 all24/gap24 all16/slots all24/slots add16/slots add24/slots"""


def roster():
    for m in SIZES:
        for style in STYLES:
            yield f"suffix-{m}-{style}", m, style, 732050003+m


def data(name, m, style, seed):
    _, full, _, _ = base.domain()
    match style:
        case "cluster8":
            rows, perm = base.sample(m, "noise8", seed)
            # Same rows, preserving order within each of the two groups.
            rows.sort(key=full.__contains__)
        case _:
            rows, perm = base.sample(m, style, seed)
    raw, r = base.materialize(name, m, style, seed, rows, perm)
    previous, markers = -1, 0
    for i, v in enumerate(rows):
        if v not in full:
            markers += (i-previous-1)//255
            previous = i
    r["markers"] = markers
    require(markers <= (m-r["patches"])//255, "gap bound")
    if style == "cluster8":
        require(markers == 0, "contiguous rows")
    return raw, r


def generate():
    row_match.FIXTURES.mkdir(parents=True, exist_ok=True)
    for spec in roster():
        name, m, style, _ = spec
        raw, r = data(*spec)
        factor_inputs.check(raw, r)
        if style == "all":
            ref = r
        if style not in ("pairs", "special"):
            require(all(r["d"+str(i)] == ref["d"+str(i)] for i in range(6)), "changed weights")
        if style == "noise8":
            noisy = r
        if style == "cluster8":
            require(all(noisy[k] == r[k] for k in ("patches", "fixups", "nnz", "distinct")), "reordering")
        if style == "all" and m >= 65536:
            require(r["distinct"] == 65536, "full code range not covered")
        (row_match.FIXTURES/(name+".pmm1")).write_bytes(raw)
        yield r


def archive(write=False):
    records = row_compact.read(ROOT/"profiles.csv")
    require(len(records) == 48 and len({r["inputs"] for r in records}) == len(records), "suffix inputs")
    refs = {}
    for spec, r in zip(roster(), records, strict=True):
        name, m, style, seed = spec
        require(spec == (r["case"], int(r["m"]), r["suite"], int(r["seed"])), "suffix roster")
        if write:
            path = row_match.FIXTURES/(name+".pmm1")
            if not path.is_file():
                path.parent.mkdir(parents=True, exist_ok=True)
                path.write_bytes(data(*spec)[0])
            factor_inputs.check(path.read_bytes(), r)
        refs[name] = r
    return refs


def costs(r):
    m, f, p, z = (int(r[k]) for k in ("m", "fixups", "patches", "markers"))
    old = base.costs(r)
    out = {name: old[name] for name in NAMES[:4]}
    for method in NAMES[4:]:
        size = 9+(2*m+4*f if method.endswith("16") else 3*m)
        if method.startswith("nine"):
            size += 9*p
        elif method.startswith("add"):
            size += 7*p
        else:
            size += 4*(p+z)
        out[method] = (size, 2080) if p <= m//4 or method.startswith("all") else old["wide5"]
    return out


def cap(method, r):
    return base.cap(method, r)


def check_plans(refs, actual, setup=False):
    require(refs.keys() == actual.keys() and len(actual) == 48, "suffix input set")
    for name, row in refs.items():
        wanted = costs(row)
        if setup:
            wanted = {"setup-"+m: cost for m, cost in wanted.items()}
        require(actual[name] == wanted, f"{name}: suffix plans {actual[name]} vs {wanted}")


class Pack:
    NAMES = tuple("setup-"+m for m in NAMES)
    PAIRS = [("setup-"+a, "setup-"+b) for a, b in PAIRS]

    @staticmethod
    def check_plans(refs, actual):
        check_plans(refs, actual, True)


if __name__ == "__main__":
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--prepare", action="store_true")
    parser.add_argument("--check", action="store_true")
    args = parser.parse_args()
    if args.prepare:
        output(ROOT/"profiles.csv", generate(), args.check)
        print("verified", len(archive(True)), "suffix inputs")
    else:
        output(ROOT/"recovery.csv", row_recovery.recovery("row-suffix", "row-suffix-pack",
                                                         archive(), PAIRS), args.check)
