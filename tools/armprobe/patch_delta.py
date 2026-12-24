"""Separate changes in dispatch from changes in left-side run extraction."""
import argparse
import collections

if __package__:
    from . import patch_cases as pc, product_report as pr
    from .product_delta import CACHE
    from .report import require
else:
    import patch_cases as pc
    import product_report as pr
    from product_delta import CACHE
    from report import require

STAGES = ("product-patch", "product-single", "product-runs")
BASE = dict(zip(pc.PATCHES, pr.MIXED, strict=True))


def load(stage):
    with (pr.DEFAULT.parent/stage/"unified.csv").open() as stream:
        return pr.read(stream, pc.TOTALS, pc.NAMES)


def diff(a, b):
    return {k for k in a if a[k] != b[k]}


def predict(new, base):
    """Empirical per-panel dispatch difference on the pinned single-segment build."""
    if not new["mixed"]:
        return 39
    if new["table_B"] > 65536:
        return None
    return (23+3*new["m"]+17*new["mixed"]+9*new["dense_segments"]-5*base["dense_segments"])


def compare(stages):
    require(len(stages) == len(STAGES), "wrong number of stages")
    require(all(g.keys() == stages[0].keys() for g in stages), "changed cases")
    dispatch, pack = [], []
    for key in sorted(stages[0]):
        groups = [s[key] for s in stages]
        for g in groups:
            pr.summarize(g, pc.NAMES)
        for name in pc.NAMES:
            a, b, c = (g[name]["fresh"] for g in groups)
            x, y, z = (g[name]["left"] for g in groups)
            require(diff(x, y) <= CACHE, "dispatch changed preparation")
            require(diff(b, c) <= CACHE, "runs changed execution")
            require(y["arena_B"] == z["arena_B"], "changed left allocation")
            if name not in BASE:
                require(diff(a, b) <= CACHE and diff(y, z) <= CACHE, "changed control")
                continue
            base = groups[1][BASE[name]]["fresh"]
            panels = (b["n"]+3)//4
            per = predict(b, base)
            gain = (base["loop_insns"]-b["loop_insns"])*panels
            observed = base["insns"]-b["insns"]
            if per is not None:
                require(gain-observed == panels*per, "dispatch prediction")
            if not b["mixed"]:
                require(diff(a, b) <= CACHE, "changed pure execution")
            elif per is None:
                require(a["insns"]-b["insns"] == 60, "wide execution changed")
            else:
                require(a["insns"] > b["insns"], "missing single-segment saving")
            fields = dict(suite=key[0], case=key[1], method=name, m=b["m"], k=b["k"], n=b["n"],
                          mixed=b["mixed"], retained_B=b["retained_B"])
            dispatch.append(dict(fields, panels=panels, base=BASE[name], base_fresh=base["insns"],
                                 segmented=a["insns"], single=b["insns"], loop_gain=gain,
                                 old_overhead=gain-base["insns"]+a["insns"], new_overhead=gain-observed,
                                 predicted_per_panel=per if per is not None else "NA", actual_gain=observed))
            pack.append(dict(fields, per_slot=y["insns"], runs=z["insns"],
                             saved=y["insns"]-z["insns"], arena_B=z["arena_B"], fresh=c["insns"]))
    return pr.panel_cost.csv_report(dispatch), pr.panel_cost.csv_report(pack)


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--check", action="store_true")
    args = p.parse_args()
    stages = [load(stage) for stage in STAGES]
    require(collections.Counter(s for s, _ in stages[0]) == pc.TOTALS, "missing inputs")
    for stage, filename, result in zip(STAGES[1:], ("dispatch.csv", "preparation.csv"), compare(stages), strict=True):
        path = pr.DEFAULT.parent/stage/filename
        if args.check:
            require(path.read_text() == result, f"stale {filename}")
        else:
            path.write_text(result)


if __name__ == "__main__":
    main()
