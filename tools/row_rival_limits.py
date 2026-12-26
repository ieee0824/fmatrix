"""Predict and verify the changes of the ARM instruction minimum on new supports."""
from argparse import ArgumentParser
from collections import Counter

from armprobe.report import require
import row_compact
import row_match
from row_order import output
import row_rivals as rival
import row_shape_limits as shapes
from row_window_limits import cover, predict as window_cost
import row_windows as win

ROOT = rival.ROOT/"limits"
FOUR = ("win4", "block8", "zip4", "carry4", "fold3", "fold4", "fold5")


def predict(r):
    m = int(r["m"])
    old = window_cost(r)
    c = {t: old[t] for t in rival.ARM if t in old}
    c.update(block8=40*m+24588, zip4=54*m+16523, carry4=53*m+16524,
             fold3=32*m+58653, fold4=39*m+21366, fold5=46*m+16144, rank6=28*m+21363)
    require(c.keys() == set(rival.ARM), "incomplete formula")
    best4 = min(c[k] for k in FOUR)
    require(best4 == c["fold5" if m <= 746 else "fold4" if m <= 5326 else "fold3"], "4-byte envelope")
    other = min(v for k, v in c.items() if k != "rank6")
    require(m >= 1200 or other < c["rank6"], "too early")
    require(m < 1273 or c["rank6"] < other, "late lead")
    return {t: c[t] for t in rival.ARM}


def describe(r):
    c = predict(r)
    four = min(c[k] for k in FOUR)
    other = min(x for k, x in c.items() if k != "rank6")
    return {**{k: r[k] for k in ("case", "m", "inputs", "bands", "U", "Kmin")}, **c,
            "best": " ".join(t for t in c if c[t] == min(c.values())),
            "best4": " ".join(t for t in FOUR if c[t] == four),
            "other_minus_rank6": other-c["rank6"], "win6_minus_rank6": c["win6"]-c["rank6"],
            "fold5_minus_fold4": c["fold5"]-c["fold4"], "fold4_minus_fold3": c["fold4"]-c["fold3"]}


def controls():
    full = [tuple(sorted(x % 128 for x in v)) for v in cover(128, 8, 8)]
    for label, rows, sizes in (("full", full, (745, 746, 747, 799, 800, 1199, 1200, 5326, 5327)),
                               ("repeat", [tuple(range(16))], (1200, 1272, 1273))):
        for m in sizes:
            r = shapes.make_case(f"rival-{label}-{m}", rows, m, 20261227110+m+int(label == "repeat"))
            raw = (row_match.FIXTURES/(r["case"]+".pmm1")).read_bytes()
            info = win.support(raw, m)
            require((r["U"], r["Kmin"], r["bands"]) == ((1152, 288, 9) if label == "full" else (8, 4, 1)),
                    "support extreme")
            require(all(info[t] == r[t] for t in ("bands", "Kmin", "U")), "different supports")
            yield {**r, **info}


def observed(path, ledger):
    rows = row_compact.read(path)
    prod = {(r["case"], r["method"]): r for r in rows if r["phase"] == "full"}
    require(2*len(prod) == len(rows) == 2*len(ledger)*len(rival.ARM), "ARM roster")
    for key, r in ledger.items():
        for name, v in predict(r).items():
            a = prod[key, name]
            require(v == int(a["insns"]), f"{key}/{name}: {a['insns']} vs {v}")
            if name in rival.NEW:
                initial, q = rival.guest_reads(name)
                require(int(a["work_read_B"]) == 8*(initial+q*int(r["m"])), "table accesses")
    print(len(prod), "guest counts exact")


if __name__ == "__main__":
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--predict", action="store_true")
    parser.add_argument("--check", action="store_true")
    parser.add_argument("--offline", action="store_true")
    args = parser.parse_args()
    cases = win.archive()
    rows = list(controls())
    output(ROOT/"inputs.csv", rows, args.check or not args.predict)
    estimates = list(map(describe, [*cases.values(), *rows]))
    v = estimates[-len(rows):]
    require([r["fold5_minus_fold4"] for r in v[:3]] == [-7, 0, 7], "5-4 switch")
    require([r["win6_minus_rank6"] for r in v[3:5]] == [-4, 2], "6-byte switch")
    require([r["other_minus_rank6"] for r in v[5:7]+v[-2:]] == [-2, 2, -12, 4], "extreme switch")
    require([r["fold4_minus_fold3"] for r in v[7:9]] == [-5, 2], "4-3 switch")
    output(ROOT/"predicted.csv", estimates, args.check or not args.predict)
    if not args.predict:
        tested = {k: r for k, r in cases.items() if int(r["m"]) <= 16384}
        observed(rival.ROOT/"armv6.csv", tested)
        print(Counter(describe(r)["best"] for r in tested.values()))
        ledger = {r["case"]: r for r in rows}
        if not args.offline:
            output(ROOT/"armv6.csv", shapes.run_cases(ledger, rival.ARM, "rival"), args.check)
        observed(ROOT/"armv6.csv", ledger)
