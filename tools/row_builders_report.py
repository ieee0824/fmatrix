"""Aggregate the registered build-only contrasts, retaining failed decisions."""
from argparse import ArgumentParser
from collections import Counter
from decimal import Decimal
from statistics import median

from armprobe.report import require
from row_compact import read
from row_order import output
import row_compactcut as compact
import scan_common


def med(values):
    return f"{median(list(values)):.6f}"


def report(mode, source, plan):
    root = scan_common.folder(mode, True)
    clocks = [read(d/"clock.csv")[0] for d in (root, root/"repeat")]
    extra = any(20*int(r["any_flag"]) >= 3*int(r["batches"]) for r in clocks)
    require((root/"replication").is_dir() == extra, "replication rule for "+mode)
    rows = read(root/("four.csv" if extra else "paired.csv"))
    paired = {(r["case"], r["method"], r["reference"]): r for r in rows}
    counts = read(compact.ROOT/"arm"/source)
    arm = {(r["case"], "setup-"+r["method"]): r for r in counts if r["phase"] == "setup"}
    cases = {r["case"]: int(r["m"]) for r in read(compact.ROOT.parent/"profiles.csv")}
    require(len(cases) == 60 and len(paired) == len(rows) == len(plan.PAIRS)*60, "paired roster")
    require(len(arm) == len(plan.NAMES)*60, "ARM roster")
    for case in cases:
        for a, b in plan.PAIRS:
            x, y = arm[case, a], arm[case, b]
            require(all(x[k] == y[k] for k in ("left_B", "work_B", "m", "k")), "layout")
            require(int(x["m"]) == cases[case], "mismatch")
            require((case, a, b) in paired, "missing contrast")
    for synth in (False, True):
        subset = [case for case, m in cases.items() if (m == 4099) == synth]
        require(len(subset) == (12 if synth else 48), "sources")
        for ref in ("table", "bits"):
            contrasts = [(a, b) for a, b in plan.PAIRS if b.startswith("setup-bits-") == (ref == "bits")]
            if not contrasts:
                continue
            for method in (*compact.ORIGINAL, "all"):
                keys = [(c, a, b) for c in subset for a, b in contrasts
                        if method == "all" or compact.underlying(a) == method]
                raw = [paired[key] for key in keys]
                wins = Counter(r["overall" if extra else "decision"] for r in raw)
                line = dict(experiment=mode, source="synthetic" if synth else "public",
                            method=method, baseline=ref, cases=len(keys))
                for i in range(1, 5):
                    k = f"speed{i}"
                    line[k] = med(Decimal(r[k]) for r in raw) if extra or i < 3 else ""
                for k in ("faster", "slower", "unresolved", "reversal"):
                    line[k] = wins[k]
                require(sum(line[k] for k in wins) == len(keys), "unexpected verdict")
                for field in ("insns", "allocated_B"):
                    ratios = [Decimal(arm[c, b][field])/Decimal(arm[c, a][field])
                              for c, a, b in keys]
                    line["arm_"+field+"_ratio"] = med(ratios)
                    line["arm_"+field+"_reduced"] = sum(x > 1 for x in ratios)
                yield line


if __name__ == "__main__":
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true")
    args = parser.parse_args()
    result = list(report("row-compactcut-pack", "counts.csv", compact.Pack))
    result += list(report("row-listcut-pack", "lists.csv", compact.ListPack))
    require(len(result) == 42, "wrong summaries")
    output(compact.ROOT/"builders.csv", result, args.check)
