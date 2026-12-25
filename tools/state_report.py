"""Compare search costs with a fixed, bit-identical mixed plan and product."""
import argparse
from collections import defaultdict
from pathlib import Path

from armprobe import state
from armprobe.report import require
from chain_native import csv_text
import contest_arm as arm
import contest_common as cm
import joint_common as jc

FIELDS = ("left_insns", "first_insns", "left_read_B", "left_write_B", "left_stack_read_B",
          "left_stack_write_B", "left_fills", "left_cold_B")
PAIRS = (("joint-state", "joint-exact"), ("joint-auto", "joint-exact"),
         ("joint-auto", "joint-state"))


def render(stream, refs):
    cases = arm.read(stream, refs, "state")
    rows = []
    groups = defaultdict(list)
    for name, plans in sorted(cases.items()):
        ref = refs[name]
        records = {}
        for method in state.NAMES:
            a, b = (plans[method][key] for key in ("left", "fresh"))
            row = {k: a[k] for k in state.c.BASE+("method",)+state.c.INFO}
            row.update({k: ref[k] for k in ("active", "values", "tested")})
            row.update({"left_"+k: a[k] for k in ("insns", "read_B", "write_B",
                                                 "stack_read_B", "stack_write_B", "fills", "cold_B")})
            row.update(fresh_insns=b["insns"], first_insns=a["insns"]+b["insns"])
            records[method] = row
            rows.append(row)
        for suite in sorted({"all", ref["suite"], cm.cohort(ref["suite"])}):
            for candidate, baseline in PAIRS:
                groups[suite, candidate, baseline].append((records[candidate], records[baseline]))
    return aggregate(rows, groups, FIELDS)


def aggregate(rows, groups, fields):
    """Report wins, ties and equal-weight median ratios for each pair of plans."""
    totals = []
    for (suite, candidate, baseline), group in sorted(groups.items()):
        row = dict(suite=suite, method=candidate, reference=baseline, cases=len(group))
        for field in fields:
            row[field+"_wins"] = sum(x[field] < y[field] for x, y in group)
            row[field+"_ties"] = sum(x[field] == y[field] for x, y in group)
            row[field+"_ratio"] = cm.median_ratio((x[field], y[field]) for x, y in group)
        totals.append(row)
    return {"summary.csv": csv_text(rows), "totals.csv": csv_text(totals)}


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--dir", type=Path, default=cm.RESULTS/"chain-state")
    p.add_argument("--check", action="store_true")
    args = p.parse_args()
    with (args.dir/"unified.csv").open() as stream:
        files = render(stream, jc.archive())
    for name, text in files.items():
        path = args.dir/name
        if args.check:
            require(text == path.read_text(), "different state totals "+name)
        else:
            path.write_text(text)


if __name__ == "__main__":
    main()
