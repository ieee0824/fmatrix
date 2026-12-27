"""Test fixed-stride and direct-rank instruction crossovers on previously unseen rows."""
from argparse import ArgumentParser
from collections import Counter

from armprobe.report import require
import row_compact
import row_match
import row_offsets as off
from row_order import output
import row_rival_limits as prior
import row_shape_limits as shapes
from row_window_limits import cover
import row_windows as win

ROOT = off.ROOT/"limits"
FOUR = ("carry4", "block8", "fold3", "fold4", "fold5", "stride7", "stride9", "stride5")
FIVE = FOUR+("rank5",)


def predict(r):
    m = int(r["m"])
    old = prior.predict(r)
    c = {t: old[t] for t in off.ARM if t in old}
    c.update(stride7=38*m+19964, stride9=29*m+58119, stride5=47*m+13600,
             rank5=27*m+55376, rank5pad=24*m+55376)
    require(c.keys() == set(off.ARM), "incomplete formula")
    four = "stride5" if m <= 707 else "stride7" if m <= 4239 else "stride9"
    five = four if m <= 3219 else "rank5"
    require([k for k in FOUR if c[k] == min(c[z] for z in FOUR)] == [four], "4-byte envelope")
    require([k for k in FIVE if c[k] == min(c[z] for z in FIVE)] == [five], "5-byte envelope")
    require(c["rank5"] == c["rank5pad"]+3*m, "padding")
    require(m >= 800 or min(c.values()) < c["rank6"], "early")
    require(m < 1273 or m >= 8504 or c["rank6"] < min(v for k, v in c.items() if k != "rank6"),
            "central range")
    require(m < 8504 or c["rank5pad"] < min(v for k, v in c.items() if k != "rank5pad"), "late")
    return {t: c[t] for t in off.ARM}


def describe(r):
    c = predict(r)
    others = min(v for k, v in c.items() if k != "rank6")
    return {**{k: r[k] for k in ("case", "m", "inputs", "bands", "U", "Kmin")}, **c,
            "best": " ".join(k for k in c if c[k] == min(c.values())),
            "best4": min(FOUR, key=c.get), "best5": min(FIVE, key=c.get),
            "stride5_minus_7": c["stride5"]-c["stride7"], "stride7_minus_9": c["stride7"]-c["stride9"],
            "stride7_minus_rank5": c["stride7"]-c["rank5"], "others_minus_rank6": others-c["rank6"],
            "rank6_minus_rank5pad": c["rank6"]-c["rank5pad"], "rank6_minus_rank5": c["rank6"]-c["rank5"]}


def controls():
    full = [tuple(sorted(x % 128 for x in v)) for v in cover(128, 8, 8)]
    repeat = [tuple(sorted((120+x) % 128 for x in range(16)))]
    for label, rows, sizes in (("full", full, (707, 708, 799, 800, 3219, 3220, 4239, 4240, 8503, 8504)),
                               ("repeat", repeat, (1272, 1273, 8503, 8504, 34012, 34013, 34014))):
        for m in sizes:
            r = shapes.make_case(f"offset-{label}-{m}", rows, m, 20261227600+m+int(label == "repeat"))
            raw = (row_match.FIXTURES/(r["case"]+".pmm1")).read_bytes()
            info = win.support(raw, m)
            require((r["U"], r["Kmin"], r["bands"]) == ((1152, 288, 9) if label == "full" else (8, 4, 1)),
                    "support extreme")
            require(all(info[t] == r[t] for t in ("bands", "Kmin", "U")), "different support counts")
            yield {**r, **info}


def observed(path, ledger):
    rows = row_compact.read(path)
    prod = {(r["case"], r["method"]): r for r in rows if r["phase"] == "full"}
    require(2*len(prod) == len(rows) == 2*len(ledger)*len(off.ARM), "ARM roster")
    for key, r in ledger.items():
        for name, v in predict(r).items():
            a = prod[key, name]
            require(v == int(a["insns"]), f"{key}/{name}: {a['insns']} vs {v}")
            if name not in ("dense", "direct16"):
                initial, q = off.guest_reads(name)
                require(int(a["work_read_B"]) == 8*(initial+q*int(r["m"])), "table accesses")
    print(len(prod), "guest counts exact", Counter(describe(r)["best"] for r in ledger.values()))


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
    require([r["stride5_minus_7"] for r in v[:2]] == [-1, 8], "5-7 switch")
    require([r["others_minus_rank6"] for r in v[2:4]+v[10:12]] == [-4, 2, -12, 4], "extreme switch")
    require([r["stride7_minus_rank5"] for r in v[4:6]] == [-3, 8], "7-rank5 switch")
    require([r["stride7_minus_9"] for r in v[6:8]] == [-4, 5], "7-9 switch")
    require([r["rank6_minus_rank5pad"] for r in v[8:10]+v[12:14]] == [-1, 3, -1, 3], "6-byte crossover")
    require([r["rank6_minus_rank5"] for r in v[-3:]] == [-1, 0, 1], "tight crossover")
    output(ROOT/"predicted.csv", estimates, args.check or not args.predict)
    if not args.predict:
        observed(off.ROOT/"armv6.csv", {k: r for k, r in cases.items() if int(r["m"]) <= 16384})
        ledger = {r["case"]: r for r in rows}
        if not args.offline:
            output(ROOT/"armv6.csv", shapes.run_cases(ledger, off.ARM, "offset"), args.check)
        observed(ROOT/"armv6.csv", ledger)
