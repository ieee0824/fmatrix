"""Hold the packed plans fixed and check the six boundary-search comparisons."""
import argparse
from collections import defaultdict
from pathlib import Path

from armprobe.report import require
import contest_arm as arm
import contest_common as cm
import lattice_common as lc
import state_report as sr


def render(stream, refs):
    cases = arm.read(stream, refs, "lattice")
    rows = []
    groups = defaultdict(list)
    for name, plans in sorted(cases.items()):
        ref = refs[name]
        for candidate, baseline in lc.lat.PAIRS:
            order = lc.arrangement(candidate)
            info = {k: int(ref[order+"_"+k]) for k in lc.MEASURES}
            category = "fewer" if info["candidates"] < info["width"] else "all-boundaries"
            pair = []
            for label in (candidate, baseline):
                a, b = (plans[label][key] for key in ("left", "fresh"))
                row = {k: a[k] for k in lc.lat.c.BASE+("method",)+lc.lat.c.INFO}
                row.update(order=order, category=category, **info)
                row.update({"left_"+k: a[k] for k in ("insns", "read_B", "write_B", "stack_read_B",
                                                     "stack_write_B", "fills", "cold_B")})
                row.update(fresh_insns=b["insns"], fresh_cold_B=b["cold_B"],
                           first_insns=a["insns"]+b["insns"])
                pair.append(row)
                rows.append(row)
            for suite in ("all", ref["suite"], category):
                groups[suite, candidate, baseline].append(pair)
    return sr.aggregate(rows, groups, sr.FIELDS+("arena_B", "fresh_cold_B"))


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--dir", type=Path, default=cm.RESULTS/"chain-lattice")
    p.add_argument("--check", action="store_true")
    args = p.parse_args()
    with (args.dir/"unified.csv").open() as stream:
        files = render(stream, lc.archive())
    for name, text in files.items():
        path = args.dir/name
        if args.check:
            require(text == path.read_text(), "different lattice totals "+name)
        else:
            path.write_text(text)


if __name__ == "__main__":
    main()
