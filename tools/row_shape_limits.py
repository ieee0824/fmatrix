"""Predict all eight ARM1176 counts and test the first and last possible crossovers."""
from argparse import ArgumentParser
from array import array
from collections import Counter
from random import Random

from armprobe import probe
from armprobe.product_cases import Problem
from armprobe.report import require
import factor_inputs
import row_cache_policy as policy
import row_compact
import row_compact_arm
import row_fragments
import row_groups
import row_holdout
import row_intervals as ri
import row_match
from row_order import output
from row_shapes import ROOT

LIMITS = ROOT/"limits"
NAMES = policy.SHAPES


def predict(r):
    m, h, t, k, top, u = (int(r[x]) for x in ("m", "last", "part4", "Kmin", "Kexact", "U"))
    regions = 1+int(u > 2048)+int(u > 4096)
    cost = {
        "local6": 47*m+12141,
        "part4": 44*m+906+38*t+484*h,
        "free4": 44*m+906+38*k+484*h,
        "short4": 44*m+902+39*k+484*h,
        "exact4": 44*m+902+39*top+484*h,
        "shape4": 44*m+889+7*(k+u)+26*regions+511*h,
        "direct16": 71*m+72,
        "dense": 444*m+986,
    }
    require(k >= 4 and k <= 1792 and 8-h <= u <= 4*k and tuple(cost) == NAMES, "physical range")
    keep = ("direct16", "local6", "free4", "shape4")
    best = min(cost[v] for v in keep)
    require(min(cost.values()) == best, "discarded a winner")
    require(m >= 35 or best == cost["direct16"], "direct guarantee")
    require(m < 17353 or best == min(cost["free4"], cost["shape4"]), "interval guarantee")
    diff = 3*k+7*(4*k-u)+17-26*regions-27*h
    require(cost["free4"]-cost["shape4"] == diff and (diff > 0 or h and k <= 12), "suffix exception")
    return cost


def summary(r):
    costs = predict(r)
    return {**{k: r[k] for k in ("case", "m", "inputs", "U", "Kmin", "Kexact", "last")},
            **costs, "winners": " ".join(k for k in costs if costs[k] == min(costs.values())),
            "local_minus_shape": costs["local6"]-costs["shape4"],
            "free_minus_shape": costs["free4"]-costs["shape4"]}


def observed(path, ledger):
    rows = row_compact.read(path)
    actual = {(r["case"], r["method"]): r for r in rows if r["phase"] == "full"}
    require(len(rows) == 2*len(actual) == 2*len(ledger)*len(NAMES), "guest coverage")
    for key, r in ledger.items():
        for method, prediction in predict(r).items():
            a = actual[key, method]
            require(int(a["insns"]) == prediction, f"{key}/{method}, {a['insns']} != {prediction}")
            if method == "shape4":
                expected = 16*int(r["m"])+int(a["work_B"])+1439+216*int(r["last"])
                require(int(a["write_B"]) == expected, "unexpected extra stores")
    print(path.parent.name, len(actual), "guest counts exact")


def make_case(key, rows, m, seed):
    rhs = Random(seed)
    b = array("b", (rhs.randrange(-128, 128) for _ in range(512)))
    a = array("b", [0])*(128*m)
    for i in range(m):
        for col in rows[i % len(rows)]:
            a[128*i+col] = 1
    raw, inputs, answer = row_groups.raw_input(Problem(key, m, 128, 4, a, b))
    row_match.FIXTURES.mkdir(exist_ok=True, parents=True)
    (row_match.FIXTURES/(key+".pmm1")).write_bytes(raw)
    # No matched-plan layout is used for this cohort.
    ref = dict(case=key, m=m, k=128, n=4, degree=16, inputs=inputs, answer=answer, left_B=0, work_B=0)
    factor_inputs.check(raw, ref)
    stat = ri.plan(ref, row_fragments.intervals(raw, ref))
    return {**ref, **stat}


def controls():
    pure = [tuple(range(16))]
    suffix = pure+[tuple(range(1, 17)), (*range(15), 71)]
    full = row_holdout.boundary("forced")+row_holdout.boundary("tie57")
    for label, rows, sizes in (("first", pure, (1, 34, 35)), ("suffix", suffix, (54, 55, 56)),
                                ("last", full, (17352, 17353))):
        for m in sizes:
            key = f"limit-{label}-{m}"
            stat = make_case(key, rows, m, 2026122607+m)
            expect = {"first": (4, 8, 0), "suffix": (4, 16, 1), "last": (1792, 7168, 1)}[label]
            require((stat["Kmin"], stat["U"], stat["last"]) == expect, f"{key} support: {stat}")
            yield stat


def run_cases(ledger, names=NAMES, experiment="shape"):
    def layout(method, items):
        if method not in ("part4", "free4", "short4", "exact4", "shape4"):
            return policy.shape(method, items)
        return (*ri.sizes(items[1], items[1])[method], 0, 0, 0)
    data = []
    jobs = {name: (None, r) for name, r in ledger.items()}
    out, pcs = probe.build(experiment=experiment)
    for i, method in enumerate(names):
        def one(reverse):
            return row_compact_arm.evaluate(out, pcs, jobs, reverse, names=(method,), layout=layout,
                                            fixtures=row_match.FIXTURES, variant=i)
        first = one(False)
        require(first == one(True), "order conflict")
        data.extend(first.values())
    return data


if __name__ == "__main__":
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--predict", action="store_true", help="generate fixed predictions before the guest")
    parser.add_argument("--check", action="store_true")
    parser.add_argument("--offline", action="store_true")
    args = parser.parse_args()
    cases = ri.ledger()
    for folder, cohort in ((ROOT, tuple(cases)[:24]), (ROOT/"small", tuple(cases)[24:])):
        observed(folder/"armv6.csv", {k: cases[k] for k in cohort if int(cases[k]["m"]) <= 16384})
    rows = list(controls())
    output(LIMITS/"inputs.csv", rows, args.check or not args.predict)
    ledger = {r["case"]: r for r in rows}
    predictions = list(map(summary, [*cases.values(), *rows]))
    output(LIMITS/"predicted.csv", predictions, args.check or not args.predict)
    print(Counter(r["winners"] for r in predictions[-8:]))
    if not args.predict:
        if not args.offline:
            output(LIMITS/"armv6.csv", run_cases(ledger), args.check)
        observed(LIMITS/"armv6.csv", ledger)
