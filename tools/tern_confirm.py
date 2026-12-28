"""Compare two disjoint measurement periods on the same fixed fringe strata."""
import argparse
from collections import Counter

from tern_groups import strata, summarize
from tern_load import RULES, repeat, show, stability
from tern_product import ROOT, require, save
from tern_repeated import outcome

LABELS = ("faster", "slower", "held", "mixed", "opposite", "insufficient")


def by_case(rows):
    data = {row["case"]: row for row in rows}
    require(len(rows) == len(data) and rows, "empty or duplicate contrast")
    for q in rows:
        for rule in RULES:
            label = q[rule+"_result"]
            require(label in ("faster", "slower", "held", "insufficient"), "unknown decision")
            require(bool(q[rule]) == (label != "insufficient"), "contrast coverage")
    return data


def combine(first, second):
    require(first.keys() == second.keys(), "different strata")
    for key, left in sorted(first.items()):
        phase, band, width, method, ref = key
        a, b = by_case(left), by_case(second[key])
        require(a.keys() == b.keys(), "different cases")
        for case in a:
            for k in ("n", "phase", "method", "reference"):
                require(a[case][k] == b[case][k], "changed contrast")
        for rule in RULES:
            common = [c for c in a if a[c][rule] and b[c][rule]]
            tally = Counter(outcome(a[c][rule+"_result"], b[c][rule+"_result"]) for c in a)
            require(sum(tally[x] for x in LABELS[:-1]) == len(common), "decision coverage")
            row = dict(phase=phase, band=band, n=width or "all", method=method, reference=ref,
                       rule=rule, cases=len(a), common=len(common))
            for j, data in enumerate((a, b), 1):
                row[f"all{j}"] = show([float(q["raw"]) for q in data.values()])
                row[f"same{j}"] = show([float(data[c]["raw"]) for c in common])
                row[f"clean{j}"] = show([float(data[c][rule]) for c in common])
                row[f"only{j}"] = sum(bool(q[rule]) for q in data.values()) - len(common)
            for label in LABELS:
                row[label] = tally[label]
            yield row


def report(check, raw=False):
    family = "fringe"
    root = ROOT/"rerun"
    if raw:
        suites = [family, family+"4"]
        for suite in suites:
            stability(suite, True)
        repeat(suites, check)
    first, shapes, initial = strata(family)
    second, more, later = strata(family, root)
    require(shapes == more and initial.keys() == later.keys(), "changed shape or contrast")
    save(ROOT/(family+"-groups.csv"), list(summarize(first)), True)
    save(root/(family+"-groups.csv"), list(summarize(second)), check)
    rows = list(combine(first, second))
    save(root/(family+"-confirm.csv"), rows, check)
    print(family, len(rows), "cross-period comparisons")


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("--check", action="store_true")
    cli.add_argument("--raw", action="store_true", help="include all raw input and clock checks")
    args = cli.parse_args()
    report(args.check, args.raw)
