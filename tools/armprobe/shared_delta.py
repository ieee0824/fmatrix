"""Verify the preparation-only change across pinned shared-column builds."""
import argparse
import csv
import io
from pathlib import Path

if __package__:
    from . import band_report as br
    from .report import require
else:
    import band_report as br
    from report import require


# Re-linking changes addresses, including some stack and constant addresses.
# Do not use cross-build cache deltas as a test for equal arithmetic.
CACHE = {"l1_rmiss", "l1_wmiss", "l1_dirty_evictions", "l1_dirty_end",
         "arena_rmiss", "work_rmiss"}
STAGES = ("shared", "shared-scan", "shared-emit")
BOUNDED = STAGES + ("shared-bounded",)


def load(directory):
    with (directory/"unified.csv").open() as source:
        groups = br.read(source, shared=True)
    return {(suite, case, method, phase): row
            for (suite, case), methods in groups.items()
            for method, stages in methods.items()
            for phase, row in stages.items()}


def independent(groups, stage):
    """Recompute crossover with the same armcsr per input from raw phases."""
    result = {}
    for key, v in groups.items():
        suite, case, method, phase = key
        if phase != "left" or not method.startswith("shared-"):
            continue

        def cost(name):
            rows = [groups[suite, case, name, part] for part in br.layout.PHASES]
            return rows[0]["insns"], sum(r["insns"] for r in rows[1:])

        base, each = cost("armcsr")
        prep, steady = cost(method)
        repeat = 0
        if each > steady:
            repeat = max(1, (prep-base)//(each-steady)+1)
            require(prep+repeat*steady < base+repeat*each and
                    (repeat == 1 or prep+(repeat-1)*steady >= base+(repeat-1)*each),
                    "reuse boundary")
        result[key] = {f"{stage}_left": prep, f"{stage}_arena_B": v["arena_B"],
                       f"{stage}_reuse": repeat}
    return result


def compare(stages):
    require(len(stages) in (len(STAGES), len(BOUNDED)), "missing stage")
    first = stages[0]
    keys = set(first)
    for index, other in enumerate(stages[1:], 1):
        require(set(other) == keys, "phase coverage changed")
        for key, r in first.items():
            v = other[key]
            changed = {k for k in r if r[k] != v[k]}
            if key[2].startswith("shared-") and key[3] == "left":
                require(not changed.intersection(list(r)[:list(r).index("arena_B")]),
                        f"pair plan changed at {key}")
                extra = v["arena_B"]-r["arena_B"]
                require(0 <= extra <= (4*v["k"]+7)//8*8, f"too much scratch at {key}")
                if index == 2:
                    require(v["arena_B"] == stages[1][key]["arena_B"], "emitter changed storage")
                if index == 3:
                    require(extra <= 4096 and v["arena_B"] <= stages[2][key]["arena_B"],
                            "window exceeded allocation limit")
            else:
                require(changed <= CACHE, f"unrelated counter changed at {key}: {changed-CACHE}")
    tables = [independent(g, stage.removeprefix("shared-")) for g, stage in
              zip(stages, BOUNDED[:len(stages)], strict=True)]
    out = io.StringIO()
    writer = None
    for key in sorted(tables[0]):
        suite, case, method, _ = key
        row = dict(suite=suite, case=case, layout=method, k=first[key]["k"],
                   fresh_insns=sum(first[suite, case, method, p]["insns"] for p in ("right", "mul")))
        for t in tables:
            row.update(t[key])
        if writer is None:
            writer = csv.DictWriter(out, list(row), lineterminator="\n")
            writer.writeheader()
        writer.writerow(row)
    require(writer is not None, "missing shared left measurements")
    return out.getvalue()


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--dir", type=Path, default=br.SHARED.parent)
    p.add_argument("--check", action="store_true")
    p.add_argument("--bounded", action="store_true")
    args = p.parse_args()
    stages = BOUNDED if args.bounded else STAGES
    result = compare([load(args.dir/stage) for stage in stages])
    path = args.dir/stages[-1]/"preparation.csv"
    if args.check:
        require(path.read_text() == result, "outdated preparation comparison")
    else:
        path.write_text(result)


if __name__ == "__main__":
    main()
