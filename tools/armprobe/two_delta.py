"""Confirm equal mathematical products and decode 21-format preparation changes."""
import argparse
from statistics import median

if __package__:
    from . import two_report as report, patch_delta as pd
else:
    import two_report as report
    import patch_delta as pd

require, pr, cases = report.require, report.pr, report.inputs
STAGES = ("two", "separated", "mask", "cuts", "parity", "final")


def read(stage, totals):
    path = pr.DEFAULT.parent/("product-"+stage)/"unified.csv"
    with path.open() as stream:
        return pr.read(stream, totals, cases.NAMES)


def compare(before, after, stage):
    require(before.keys() == after.keys(), "changed input set")
    for key in before:
        for name in cases.NAMES:
            a, b = before[key][name], after[key][name]
            # Building a new binary may shift stack data between cache
            # sets. Neither instructions nor logical byte counts can move.
            require(pd.diff(a["fresh"], b["fresh"]) <= pd.CACHE,
                    f"changed multiply {stage}, {key}, {name}")
            left, right = a["left"], b["left"]
            require(all(left[k] == right[k] for k in pr.META+pr.GEOMETRY+["mixed","second","arena_B"]),
                    f"changed representation {stage}, {key}, {name}")
            modified = name in cases.TWO
            if stage == "parity":
                modified = name in pr.RANGES
            elif stage in ("mask", "final", "carry"):
                modified = name in pr.RANGES and name.startswith("local-")
                if stage == "mask":
                    modified = modified and name in cases.TWO
            if not modified:
                # The conditional instruction model also depends on
                # the binary's branch addresses.
                require(pd.diff(left,right) <= pd.CACHE | {"taken","flips","model_mispredict"},
                        f"control preparation {stage}, {key}, {name}")


def evidence(groups):
    out = []
    for suite in sorted({s for s, _ in groups})+[None]:
        rows = [pr.summarize(group,cases.NAMES) for (s,_), group in groups.items()
                if suite is None or s == suite]
        for n in report.HORIZONS:
            for label, names in [("dense", ("dense",)), ("csr", ("csr",)), ("indexed", ("indexed",)),
                                 ("one", ("local-patch",)), ("old17", report.OLD)]:
                ratios = []
                for group in rows:
                    minimum = min(report.cost(group[method], n) for method in names)
                    ratios.append((report.cost(group["local-two"], n)/minimum, group["dense"]["case"]))
                out.append(dict(suite=suite or "all", uses=n, reference=label, cases=len(rows),
                                wins=sum(v<1 for v, _ in ratios), losses=sum(v>1 for v, _ in ratios),
                                median_saved_pct=f"{100*(1-median(v for v, _ in ratios)):.6f}",
                                worst_ratio=f"{max(ratios)[0]:.6f}", worst=max(ratios)[1]))
    return pr.panel_cost.csv_report(out)


def offsets(a,b):
    compare(a,b,"carry")
    out=[]
    for suite,case in sorted(a):
        for name in pr.RANGES:
            old=a[suite,case][name]["left"]
            new=b[suite,case][name]["left"]
            out.append(dict(suite=suite,case=case,method=name,offset=case[-1],
                            m=old["m"],k=old["k"],old_left=old["insns"],new_left=new["insns"],
                            saved=old["insns"]-new["insns"],bcc_saved=old["bcc"]-new["bcc"],
                            reads_saved=old["read_B"]-new["read_B"],
                            same_fresh=a[suite,case][name]["fresh"]["insns"]))
    return pr.panel_cost.csv_report(out)


def main():
    p=argparse.ArgumentParser(description=__doc__)
    p.add_argument("--check", action="store_true")
    args=p.parse_args()
    def record(path, data):
        path = pr.DEFAULT.parent/path
        if args.check:
            require(path.read_text() == data, f"stale {path}")
        else:
            path.write_text(data)
    for suffix, totals in [("",cases.TOTALS), ("-known",cases.DEVELOPMENT)]:
        last=read(STAGES[0]+suffix,totals)
        for stage in STAGES[1:]:
            current=read(stage+suffix,totals)
            compare(last,current,stage)
            last=current
        record(f"product-final{suffix}/baselines.csv",evidence(last))
    record("product-carry/offsets.csv",offsets(read("address",cases.ADDRESSES),read("carry",cases.ADDRESSES)))


if __name__ == "__main__":
    main()
