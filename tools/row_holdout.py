"""New odd sizes, matched column permutations and forced circular edges."""
import argparse
from array import array
from random import Random

from armprobe.product_cases import Problem
from armprobe.report import require
import factor_inputs
import row_compact
import row_four_lookup
import row_groups
import row_match
import row_order
import row_quota_bound


SIZES = (257, 4093, 65521)
SUITES = ("uniform2", "arc", "arcperm", "forced", "tie57")
LEDGER = row_quota_bound.ROOT/"circle"/"holdout"/"inputs.csv"
NAMES = ("dense", "direct16", "match-one", "local6", "circle2", "quartet-wide", "overlap-wide")
PAIRS = [(new, ref) for i, new in enumerate(NAMES) if i >= 4 for ref in NAMES[:i]]


def positions(x, gaps):
    require(len(gaps) == 16 and min(gaps) >= 1 and sum(gaps) == 128, "invalid circle")
    row = []
    for d in gaps:
        row.append(x)
        x = (x+d) % 128
    return tuple(sorted(row))


def boundary(suite):
    if suite == "forced":
        rows = [positions(x, [d, 58, 57-d]+[1]*13) for x in range(128) for d in range(1, 57)]
        require(len(set(rows)) == 7168, "missing forced pair")
    else:
        # Reversing the two long gaps gives the other four choices of j.
        rows = [positions(x, [57]+[1]*(j-1)+[57]+[1]*(15-j))
                for x in range(128) for j in (1, 3, 5, 7)]
        require(len(set(rows)) == 512, "missing two-way tie")
    return rows


def problems(m, base, suites):
    for kind, suite in enumerate(suites):
        seed = base + 10*m + kind
        rng = Random(seed)
        a = array("b", [0])*(128*m)
        if suite == "arcperm":
            order = list(range(128))
            rng.shuffle(order)
            b = arc_b[:]
            for j, t in enumerate(order):
                a[t::128] = arc_a[j::128]
                b[4*t:4*t+4] = arc_b[4*j:4*j+4]
        else:
            b = array("b", (rng.randrange(-128, 128) for _ in range(512)))
            if suite in ("forced", "tie57"):
                rows = boundary(suite)
                rng.shuffle(rows)
            for i in range(m):
                if suite == "uniform2":
                    row = rng.sample(range(128), 16)
                elif suite == "arc":
                    x = rng.randrange(128)
                    row = [(x+t) % 128 for t in rng.sample(range(24), 16)]
                else:
                    row = rows[i % len(rows)]
                for j in row:
                    a[128*i+j] = 1
            if suite == "arc":
                arc_a, arc_b = a, b
        yield suite, seed, Problem(f"{suite}-{m}", m, 128, 4, a, b)


def generate(sizes=SIZES, base=2026122601, suites=SUITES):
    row_match.FIXTURES.mkdir(exist_ok=True, parents=True)
    for m in sizes:
        for suite, seed, p in problems(m, base, suites):
            raw, inputs, answer = row_groups.raw_input(p)
            if suite == "arc":
                arc_answer = answer
            if suite == "arcperm":
                require(answer == arc_answer, "column permutation changed result")
            counts = row_match.count(raw, m)
            left, work = row_match.layout(m, counts["spills"])
            r = dict(suite=suite, case=p.case, seed=seed, m=m, k=128, n=4, degree=16,
                     inputs=inputs, answer=answer, **counts, left_B=left, work_B=work)
            factor_inputs.check(raw, r)
            (row_match.FIXTURES/(p.case+".pmm1")).write_bytes(raw)
            yield r


def archive(write=False):
    rows = row_compact.read(LEDGER)
    if write and any(not (row_match.FIXTURES/(r["case"]+".pmm1")).exists() for r in rows):
        row_order.output(LEDGER, generate(), True)
    expected = [(s, m, 2026122601+10*m+i) for m in SIZES for i, s in enumerate(SUITES)]
    refs = {}
    for (suite, m, seed), r in zip(expected, rows, strict=True):
        case = f"{suite}-{m}"
        require((r["case"], r["suite"], int(r["seed"]), int(r["m"])) == (case, suite, seed, m)
                and (r["k"], r["n"], r["degree"]) == ("128", "4", "16"), "holdout roster")
        require(row_match.layout(m, int(r["spills"])) == (int(r["left_B"]), int(r["work_B"])),
                "holdout matching storage")
        if suite == "arcperm":
            require(r["answer"] == refs[f"arc-{m}"]["answer"], "holdout permutation")
        if write:
            factor_inputs.check((row_match.FIXTURES/(case+".pmm1")).read_bytes(), r)
        refs[case] = r
    return refs


def check_plans(refs, plans):
    require(refs.keys() == plans.keys() and len(refs) == 15, "holdout inventory")
    for key, plan in plans.items():
        sizes = row_four_lookup.sizes(refs[key])
        require(plan == {name: sizes[name] for name in NAMES}, key+": holdout storage")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true")
    args = parser.parse_args()
    row_order.output(LEDGER, generate(), args.check)
    print("verified", len(archive(True)), "holdout problems")
