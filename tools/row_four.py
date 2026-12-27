"""Audit two predeclared replicate pairs without pooling windows or dropping failed runs."""
import argparse
from collections import defaultdict
from datetime import datetime
from statistics import median

from armprobe.report import require
import row_order
import row_repeat
import scan_common as sc


def decision(rows):
    tags = {r["decision"] for r in rows}
    return next(iter(tags)) if len(tags) == 1 and tags <= {"faster", "slower"} else "unresolved"


def audit(root, mode):
    folders = (root, root/"repeat", root/"replication", root/"replication"/"repeat")
    tables, clocks = [], []
    for folder in folders:
        for name in ("program.sha256", "plan.csv"):
            require((root/name).read_bytes() == (folder/name).read_bytes(), "changed "+name)
        clock, table = row_repeat.load(folder, mode)
        if tables:
            require(table.keys() == tables[0].keys(), "different roster")
            require(datetime.fromisoformat(clock["first_start"]) >
                    datetime.fromisoformat(clocks[-1]["last_start"]), "not sequential")
        clocks.append(clock)
        tables.append(table)
    details, group = [], defaultdict(list)
    for key in tables[0]:
        case, name, ref = key
        rows = [table[key] for table in tables]
        for field in ("suite", "left_B", "ref_left_B", "work_B", "ref_work_B"):
            require(len({r[field] for r in rows}) == 1, "different plan")
        line = dict(case=case, method=name, reference=ref, original=decision(rows[:2]),
                    replication=decision(rows[2:]), overall=decision(rows))
        for i, r in enumerate(rows, 1):
            for k in ("speed", "passed", "windows", "decision"):
                line[k+str(i)] = r[k]
        details.append(line)
        group[name, ref].append((line, rows))
    totals = []
    for (name, ref), examples in sorted(group.items()):
        line = dict(method=name, reference=ref, cases=len(examples))
        for i in range(4):
            values = [rows[i] for d, rows in examples]
            line["speed"+str(i+1)] = f"{median(float(r['speed']) for r in values):.8f}"
            line["supported"+str(i+1)] = sum(int(r["enough"]) for r in values)
        for label in ("original", "replication", "overall"):
            for verdict in ("faster", "slower", "unresolved"):
                line[label+"_"+verdict] = sum(d[label] == verdict for d, _ in examples)
        totals.append(line)
    return details, totals


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true")
    parser.add_argument("--mode", choices=("row-locality", "row-blockfix-pack", "row-coltree-pack", "row-recut-pack", "row-livecut-pack", "row-cartesian-pack", "row-digits-pack", "row-nested", "row-quartet", "row-fragments", "row-aligned",
                                          "row-intervals", "row-windows", "row-rivals", "row-split", "row-offsets",
                                          "row-used", "row-fresh", "row-phases", "row-union", "row-few", "row-pivot", "row-bitstream", "row-gpr", "row-wrap", "row-rounded", "row-projection", "row-holes", "row-verified", "row-compactcut-pack", "row-listcut-pack", "row-radix", "row-radix-pack", "row-ragged", "row-ragged-pack", "row-tail", "row-tail-pack", "row-biaxis", "row-biaxis-pack", "row-biguard-pack", "row-streams", "row-streams-pack", "row-colex", "row-colex-pack", "row-mirror", "row-mirror-pack", "row-shelf", "row-shelf-pack", "row-overlay", "row-overlay-pack", "row-translate", "row-translate-pack", "row-priced", "row-priced-pack", "row-fence", "row-fence-pack", "row-paint", "row-paint-pack", "row-routes", "row-routes-pack", "row-partial", "row-partial-pack", "row-inside", "row-inside-pack", "row-fold-pack", "row-axis", "row-axis-pack", "row-digits", "row-cartesian", "row-livecut", "row-recut", "row-coltree", "row-blockfix", "row-suffix", "row-code16", "row-joint", "row-lineage", "row-states", "row-spans", "row-mobility", "row-emit", "row-residue", "row-join", "row-repair", "row-width"), default="row-locality")
    args = parser.parse_args()
    folder = sc.folder(args.mode, True)
    data, summary = audit(folder, args.mode)
    row_order.output(folder/"four.csv", data, args.check)
    row_order.output(folder/"four-summary.csv", summary, args.check)
