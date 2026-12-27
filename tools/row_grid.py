"""A fresh small-input grid; select one interval width only on earlier inputs."""
from argparse import ArgumentParser
from statistics import median

from armprobe.report import require
import factor_inputs
import row_compact
import row_fragments
import row_holdout
import row_match
from row_order import output
import scan_common

ROOT = row_fragments.ROOT/"small"
SIZES = (63, 127, 191, 319, 511, 767)
SUITES = row_holdout.SUITES[:4]
NAMES = ("dense", "direct16", "match-one", "local6", "circle2", "radius", "part4")
PAIRS = [(new, ref) for i, new in enumerate(NAMES) if i >= 3 for ref in NAMES[:i]]


def selection():
    data = row_compact.read(scan_common.folder("row-fragments", True)/"paired.csv")
    keys = {"uniform2-257", "arcperm-257", "forced-257"}
    scored = []
    for n in row_fragments.WIDTHS:
        a = [r for r in data if r["method"] == f"part{n}" and r["reference"] == "dense" and r["case"] in keys]
        require(len(a) == 3 and {r["case"] for r in a} == keys, "interval selection cohort")
        value = median(float(r["speed"+j]) for r in a for j in ("1", "2"))
        scored.append((value, n))
    winner = max(scored, key=lambda x: (x[0], -x[1]))[1]
    require(f"part{winner}" == NAMES[-1], "wrong width for confirmation")
    return [dict(width=n, samples=6, speed=f"{value:.9f}", selected=int(n == winner)) for value, n in scored]


def generate():
    for r in row_holdout.generate(SIZES, 2026122701, SUITES):
        raw = (row_match.FIXTURES/(r["case"]+".pmm1")).read_bytes()
        more = row_fragments.intervals(raw, r)
        yield {**r, **more}


def archive(write=False):
    rows = row_compact.read(ROOT/"inputs.csv")
    if write and any(not (row_match.FIXTURES/(r["case"]+".pmm1")).exists() for r in rows):
        output(ROOT/"inputs.csv", generate(), True)
    refs = {}
    for (m, i), r in zip(((m, i) for m in SIZES for i in range(4)), rows, strict=True):
        key = SUITES[i]+"-"+str(m)
        require((r["case"], r["suite"], int(r["seed"]), int(r["m"])) ==
                (key, SUITES[i], 2026122701+10*m+i, m), "grid changed")
        require(row_match.layout(m, int(r["spills"])) == (int(r["left_B"]), int(r["work_B"])), "grid matching")
        if i == 2:
            require(refs[f"arc-{m}"]["answer"] == r["answer"], "permuted grid answer")
        if write:
            factor_inputs.check((row_match.FIXTURES/(key+".pmm1")).read_bytes(), r)
        refs[key] = r
    return refs


def check_plans(refs, actual):
    require(actual.keys() == refs.keys() and len(refs) == 24, "small roster")
    for name, plan in actual.items():
        expected = row_fragments.sizes(refs[name], refs[name])
        require(plan == {k: expected[k] for k in NAMES}, name+": grid storage")


def crossovers():
    root = scan_common.folder("row-grid", True)
    raw = row_compact.read(root/"paired.csv")
    for suite in SUITES:
        for method in NAMES[3:]:
            seq = [r for r in raw if (r["suite"], r["method"], r["reference"]) == (suite, method, "dense")]
            by_m = {int(r["case"].split("-")[-1]): r for r in seq}
            require(len(seq) == len(SIZES) and tuple(sorted(by_m)) == SIZES, "grid sizes")
            wins = [m for m in SIZES if by_m[m]["decision"] == "faster"]
            start = min(wins, default=None)
            later = [m for m in SIZES if start and m > start and m not in wins]
            yield dict(suite=suite, method=method, first_faster=start or "NA",
                       later_nonwins=" ".join(map(str, later)) if start else "NA",
                       **{f"m{m}":by_m[m]["decision"] for m in SIZES})


if __name__ == "__main__":
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true")
    parser.add_argument("--report", action="store_true")
    args = parser.parse_args()
    if args.report:
        output(ROOT/"crossovers.csv", crossovers(), args.check)
    else:
        output(ROOT/"selection.csv", selection(), args.check)
        output(ROOT/"inputs.csv", generate(), args.check)
        print("verified", len(archive(True)), "fresh cases")
