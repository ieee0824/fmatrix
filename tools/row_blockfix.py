"""Change when repairs run, retaining identical per-256-row directories."""
from argparse import ArgumentParser

from armprobe.report import require
import row_code16
import row_compact
from row_order import output
import row_recovery
import row_suffix

ROOT = row_suffix.ROOT/"blockfix"
NAMES = ("slots", "wide5", "nine16", "nine24", "gap16", "gap24",
         "late16", "t256-16", "t512-16", "t2048-16", "late24", "t256-24", "t512-24", "t2048-24")
PAIRS = [(a, b) for i, a in enumerate(NAMES) for b in NAMES[:i]]
PRIMARY = """late16/gap16 late24/gap24 t256-16/late16 t512-16/late16 t2048-16/late16
    t256-24/late24 t512-24/late24 t2048-24/late24 t512-16/t256-16 t512-24/t256-24
    t512-16/gap16 t512-24/gap24 t512-16/nine16 t512-24/nine24
    t512-16/slots t512-24/slots t512-24/t512-16 t256-16/slots t256-24/slots"""


def generate():
    _, full, _, _ = row_code16.domain()
    records = row_suffix.archive(True)
    for name, m, style, seed in row_suffix.roster():
        rows, _ = row_code16.sample(m, "noise8" if style == "cluster8" else style, seed)
        extra = [(v & ((1 << 127)-1)).bit_count() for v in rows if v not in full]
        require(all(3 <= k <= 5 for k in extra), "support outside residual bounds")
        require(len(extra) == int(records[name]["patches"]), "wrong frequency")
        yield dict(case=name, inputs=records[name]["inputs"], one=extra.count(3), many=len(extra)-extra.count(3))


def archive(write=False):
    records = row_suffix.archive(write)
    saved = row_compact.read(ROOT/"profiles.csv")
    require(len(records) == len(saved) and {r["case"] for r in saved} == records.keys(), "window roster")
    out = {}
    for r in saved:
        k = r["case"]
        old = records[k]
        require(int(r["one"])+int(r["many"]) == int(old["patches"]) and old["inputs"] == r["inputs"],
                "unmatched window")
        out[k] = old | r
    return out


def costs(r):
    m, f, p, n1, n3 = (int(r[k]) for k in ("m", "fixups", "patches", "one", "many"))
    prev = row_suffix.costs(r)
    out = {name: prev[name] for name in NAMES[:6]}
    for label in NAMES[6:]:
        left = 1+4*((m+255)//256)+2*n1+4*n3+(2*m+2*f if label.endswith("16") else 3*m)
        out[label] = (left, 2080) if p <= m//4 else prev["wide5"]
    return out


def cap(method, r):
    return row_suffix.cap(method, r)


def check_plans(refs, actual, setup=False):
    require(refs.keys() == actual.keys() and len(actual) == 48, "blockfix input set")
    for name, row in refs.items():
        wanted = costs(row)
        if setup:
            wanted = {"setup-"+m: cost for m, cost in wanted.items()}
        require(actual[name] == wanted, f"{name}: blockfix plans {actual[name]} vs {wanted}")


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
        print("verified", len(archive(True)), "blockfix inputs")
    else:
        output(ROOT/"recovery.csv", row_recovery.recovery("row-blockfix", "row-blockfix-pack",
                                                         archive(), PAIRS), args.check)
