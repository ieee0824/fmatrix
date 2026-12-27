"""Check the sharp interval of possible ARM1176 winners for the eight-way triple comparison."""
from argparse import ArgumentParser

from armprobe.report import require
import row_cache_policy as policy
import row_compact
import row_holdout
import row_intervals as ri
from row_order import output
import row_shape_limits as shapes
from row_triples import ROOT, NEW

LIMITS = ROOT/"limits"
NAMES = policy.TRIPLES


def predict(r):
    m = int(r["m"])
    base = shapes.predict(r)
    base.update(circle=44*m+55458, triple8=44*m+32402, triple7=39*m+65676)
    costs = {a: base[a] for a in NAMES}
    best = min(costs.values())
    t = costs["triple7"]
    require(costs["triple8"] < costs["circle"] and best < costs["triple8"], "eight-load exclusion")
    require((t < costs["triple8"]) == (m >= 6655) and (t < costs["local6"]) == (m >= 6692),
            "pairwise threshold")
    require(m >= 6692 or best < t, "too early")
    require(m < 12936 or (best == t and list(costs.values()).count(t) == 1), "guaranteed winner")
    require(best < costs["dense"], "dense exclusion")
    return costs


def summary(r):
    costs = predict(r)
    return {**{k: r[k] for k in ("case", "m", "inputs", "U", "Kmin", "last")},
            **costs, "winners": " ".join(k for k in costs if costs[k] == min(costs.values())),
            **{v+"_minus_seven": costs[v]-costs["triple7"] for v in ("triple8", "local6", "shape4")}}


def observed(path, ledger):
    rows = row_compact.read(path)
    actual = {(r["case"], r["method"]): r for r in rows if r["phase"] == "full"}
    require(len(rows) == 2*len(actual) == 2*len(ledger)*len(NAMES), "incomplete triple guest")
    for key, r in ledger.items():
        m = int(r["m"])
        for method, prediction in predict(r).items():
            a = actual[key, method]
            require(int(a["insns"]) == prediction, f"{key}/{method}, {a['insns']} != {prediction}")
            if method in NEW:
                n, t, overhead = (7, 8400, 1156) if method == "triple7" else (8, 2728, 1532)
                require(int(a["work_read_B"]) == 8*(m*n+t), "missing reads in table construction")
                require(int(a["write_B"]) == 16*m+int(a["work_B"])+overhead, "incorrect stores")
    print(path.parent.name, len(actual), "guest counts exact")


def controls():
    for label, rows, sizes in (("forced", row_holdout.boundary("forced"), (6654, 6655, 6691, 6692)),
                                ("first", [tuple(range(16))], (12935, 12936))):
        for m in sizes:
            stat = shapes.make_case(f"tri-{label}-{m}", rows, m, 2026122709+m)
            if label == "forced":
                require(stat["U"] >= m and not stat["last"], "missing forced pairs")
            else:
                require((stat["Kmin"], stat["U"], stat["last"]) == (4, 8, 0), "wrong minimal table")
            yield stat


if __name__ == "__main__":
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--predict", action="store_true", help="write predictions before running new inputs")
    parser.add_argument("--check", action="store_true")
    parser.add_argument("--offline", action="store_true")
    args = parser.parse_args()
    cases = ri.ledger()
    observed(ROOT/"armv6.csv", {k: cases[k] for k in list(cases)[:24] if int(cases[k]["m"]) <= 16384})
    rows = list(controls())
    output(LIMITS/"inputs.csv", rows, args.check or not args.predict)
    ledger = {r["case"]: r for r in rows}
    predictions = list(map(summary, [*cases.values(), *rows]))
    expected = ["local6", "local6", "local6", "triple7", "shape4", "triple7"]
    require([r["winners"] for r in predictions[-6:]] == expected, "boundary witnesses")
    output(LIMITS/"predicted.csv", predictions, args.check or not args.predict)
    if not args.predict:
        if not args.offline:
            output(LIMITS/"armv6.csv", shapes.run_cases(ledger, NAMES, "triple"), args.check)
        observed(LIMITS/"armv6.csv", ledger)
