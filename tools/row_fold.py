"""Three exact collectors for the same joint digit tables, at two prices."""
from argparse import ArgumentParser
from collections import Counter
from statistics import median

from armprobe.report import require
import row_compact
import row_radix
from row_order import output
import scan_common

ROOT = row_radix.ROOT/"fold"
METHODS = ("radix", "fold", "screen", "radix-work", "fold-work", "screen-work")
NAMES = tuple("setup-"+x for x in METHODS)
PAIRS = [(a, b) for i, a in enumerate(NAMES) for b in NAMES[:i]]
PRIMARY = [(a,b) for a,b in PAIRS if a.endswith("-work") == b.endswith("-work")]


def predictor(method):
    return "radix-work" if method.endswith("-work") else "radix"


def cap(method, r):
    return row_radix.cap(predictor(method), r)


def check_plans(refs, actual):
    require(len(refs) == 64 and refs.keys() == actual.keys(), "fold roster")
    for name, r in refs.items():
        costs = row_radix.costs(r)
        expected = {method: costs[predictor(method)] for method in NAMES}
        require(actual[name] == expected, f"{name}: {actual[name]} != {expected}")


def generate():
    root = scan_common.folder("row-fold-pack", True)
    read = row_compact.read
    clocks = [read(d/"clock.csv")[0] for d in (root, root/"repeat")]
    extra = any(100*int(r["any_flag"]) >= 15*int(r["batches"]) for r in clocks)
    require((root/"replication").is_dir() == extra, "fold replication gate")
    cases = row_radix.archive()
    records = read(root/("four.csv" if extra else "paired.csv"))
    bykey = {(r["case"], r["method"], r["reference"]): r for r in records}
    require(len(bykey) == len(records) == len(PAIRS)*len(cases), "fold pairs")
    result = []
    for a,b in PRIMARY:
        label = predictor(a)
        for level in ("all", "encoded", "fallback"):
            names = [name for name,r in cases.items() if level == "all" or
                     (int(r[label+"_encoded"]) == 1) == (level == "encoded")]
            chosen = [bykey[n, a, b] for n in names]
            decisions = Counter(r["overall" if extra else "decision"] for r in chosen)
            require(set(decisions) <= {"faster", "slower", "unresolved", "reversal"}, "fold decision")
            row = dict(method=a, reference=b, level=level, cases=len(names))
            for i in range(1, 5):
                row["speed"+str(i)] = (f"{median(float(r['speed'+str(i)]) for r in chosen):.6f}"
                                       if i<=2 or extra else "")
            for verdict in ("faster", "slower", "unresolved", "reversal"):
                row[verdict] = decisions[verdict]
            result.append(row)
    return result


if __name__ == "__main__":
    ap = ArgumentParser(description=__doc__)
    ap.add_argument("--check", action="store_true")
    args = ap.parse_args()
    output(ROOT/"builders.csv", generate(), args.check)
