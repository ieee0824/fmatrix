"""Compare uncapped preparation stages and the archived 21-format controls."""
import argparse
from statistics import median

if __package__:
    from . import chain_report as cr
else:
    import chain_report as cr

pr, require, ci = cr.pr, cr.require, cr.inputs
ROOT = pr.DEFAULT.parent
STAGES = ("scan", "cuts", "runs", "stream")
STUDIES = (("", ci.TOTALS), ("-prior", ci.PRIOR), ("-known", ci.DEVELOPMENT))
FAMILIES = pr.MIXED+pr.RANGES+pr.CHAIN


def read(stage, totals, names=ci.NAMES):
    with (ROOT/stage/"unified.csv").open() as stream:
        groups = pr.read(stream, totals, names)
    return {key: pr.summarize(g, names) for key, g in groups.items()}


def compare(before, after, *, segmented=False, replay=False):
    require(before.keys() == after.keys(), "changed input set")
    names = cr.PRIOR if replay else ci.NAMES
    common = pr.META+pr.GEOMETRY+pr.extension(names)+["work_B", "out_B", "arena_B"]
    for key in before:
        for method in names:
            a, b = before[key][method], after[key][method]
            require(all(a[k] == b[k] for k in common), f"input or geometry {key} {method}")
            if not replay and (segmented or method not in ci.CHAIN):
                require(a["left_insns"] == b["left_insns"], f"control preparation {key} {method}")
            # Stream dispatch also removes a field read per right panel.
            dispatch = segmented and method in FAMILIES and a["table_B"]
            if dispatch and a["table_B"] > 65536:
                require(b["fresh_insns"] < a["fresh_insns"], f"wide stream {key} {method}")
                continue
            adjustment = 4*((a["n"]+3)//4) if dispatch else 0
            require(a["read_B"]-adjustment == b["read_B"] and
                    all(a[k] == b[k] for k in ("fresh_insns", "write_B", "bcc")),
                    f"product changed {key} {method}")


def stage_rows(stage, groups):
    for suite in ci.TOTALS:
        sample = [g for (s, _), g in groups.items() if s == suite]
        for method in ci.CHAIN:
            r = cr.aggregate(suite, sample, method)
            starts = [cr.tr.strict(g[method], [g[n] for n in cr.PRIOR]) for g in sample]
            first = [lo for lo, hi in starts if lo and not hi]
            yield dict(stage=stage, **r, always_from=len(first),
                       earliest=min(first, default=0), latest=max(first, default=0))


def evidence(groups):
    for suite in sorted({s for s, _ in groups})+[None]:
        sample = [g for (s, _), g in groups.items() if not suite or s == suite]
        for uses in cr.HORIZONS:
            for label in ("dense", "csr", "indexed", "local-patch", "local-two", "old21"):
                refs = cr.PRIOR if label == "old21" else (label,)
                price = cr.tr.cost
                pairs = [(price(g["local-chain"], uses), min(price(g[n], uses) for n in refs),
                          g["dense"]["case"]) for g in sample]
                ratios = [(v/base, name) for v, base, name in pairs]
                yield dict(suite=suite or "all", uses=uses, reference=label, cases=len(pairs),
                           wins=sum(v < b for v, b, _ in pairs), losses=sum(v > b for v, b, _ in pairs),
                           median_saved_pct=f"{100*(1-median(r for r,_ in ratios)):.6f}",
                           worst_ratio=f"{max(ratios)[0]:.6f}", worst=max(ratios)[1])


def render():
    files, stages = {}, []
    previous = None
    for stage in STAGES:
        groups = read("chain-"+stage, ci.TOTALS)
        if previous:
            compare(previous, groups, segmented=stage == "stream")
        stages.extend(stage_rows(stage, groups))
        previous = groups
    files["chain-stream/stages.csv"] = pr.panel_cost.csv_report(stages)
    seen = set()
    for suffix, totals in STUDIES:
        if suffix:
            groups = read("chain-stream"+suffix, totals)
            old = read("product-final"+("-known" if suffix == "-known" else ""), totals, cr.PRIOR)
            compare(old, groups, segmented=True, replay=True)
        for g in groups.values():
            digest = g["dense"]["inputs"]
            require(digest not in seen, "duplicated study input")
            seen.add(digest)
        files["chain-stream"+suffix+"/baselines.csv"] = pr.panel_cost.csv_report(list(evidence(groups)))
    return files


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--check", action="store_true")
    args = p.parse_args()
    for path, text in render().items():
        if args.check:
            require((ROOT/path).read_text() == text, f"stale {path}")
        else:
            (ROOT/path).write_text(text)


if __name__ == "__main__":
    main()
