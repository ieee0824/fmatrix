"""Audit the shared four-lane traversal and the upgraded controls separately."""
import argparse
import collections

if __package__:
    from . import patch_delta as delta
    from .report import require
else:
    import patch_delta as delta
    from report import require

pr, pc = delta.pr, delta.pc
STAGES = ("product-runs", "product-stream", "product-controls")
FAMILY = pr.MIXED+pc.PATCHES


def variable(r):
    # T already includes 12 for a mixed row. A pure dense row saves 1.
    return r["loop_insns"]-r["dense_segments"]+r["mixed"]


def predict(a, base):
    if not 0 < a["table_B"] <= 65536:
        return None
    return ((a["n"]+3)//4)*(variable(a)-variable(base)+2*int(a["method"] in pc.PATCHES))


def compare(stages):
    require(len(stages) == len(STAGES), "wrong stage count")
    require(all(s.keys() == stages[0].keys() for s in stages), "broken case list")
    rows, checks = [], []
    for key in sorted(stages[0]):
        g = [s[key] for s in stages]
        for group in g:
            pr.summarize(group, pc.NAMES)
        for name in pc.NAMES:
            a, b, c = (x[name]["fresh"] for x in g)
            x, y, z = (r[name]["left"] for r in g)
            require((delta.diff(x, y) | delta.diff(y, z)) <= delta.CACHE, "preparation changed")
            if name in FAMILY:
                require(delta.diff(b, c) <= delta.CACHE, "control revision changed mixed method")
                other = name.split("-")[0]+"-ops"
                ref = g[1][other]["fresh"]
                expected = predict(b, ref)
                if expected is not None:
                    observed = b["insns"]-ref["insns"]
                    require(expected == observed, "incorrect price for row dispatch")
                    require(all(a[h] > b[h] for h in ("insns", "bcc", "model_mispredict")), "stream regression")
                    require(a["read_B"]+a["write_B"] > b["read_B"]+b["write_B"], "increased accesses")
                    checks.append(dict(suite=key[0], case=key[1], method=name, base=other,
                                       panels=(b["n"]+3)//4, dense=b["dense_segments"], mixed=b["mixed"],
                                       row_score=variable(b), base_score=variable(ref),
                                       predicted_diff=expected, observed_diff=observed))
            else:
                require(delta.diff(a, b) <= delta.CACHE, "mixed revision changed control")
            require(a["work_read_B"] == b["work_read_B"] == c["work_read_B"], "right reads changed")
            rows.append(dict(suite=key[0], case=key[1], method=name, m=a["m"], k=a["k"], n=a["n"],
                             before=a["insns"], stream=b["insns"], controls=c["insns"],
                             saved=a["insns"]-c["insns"], bcc_saved=a["bcc"]-c["bcc"],
                             logical_B_saved=a["read_B"]+a["write_B"]-c["read_B"]-c["write_B"],
                             model_cold_B_saved=pr.counts(a)["cold_B"]-pr.counts(c)["cold_B"]))
    return pr.panel_cost.csv_report(checks), pr.panel_cost.csv_report(rows)


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--check", action="store_true")
    args = p.parse_args()
    stages = [delta.load(stage) for stage in STAGES]
    require(collections.Counter(s for s, _ in stages[0]) == pc.TOTALS, "missing inputs")
    for stage, f, result in zip(STAGES[1:], ("predictions.csv", "traversal.csv"), compare(stages), strict=True):
        path = pr.DEFAULT.parent/stage/f
        if args.check:
            require(path.read_text() == result, f"stale {f}")
        else:
            path.write_text(result)


if __name__ == "__main__":
    main()
