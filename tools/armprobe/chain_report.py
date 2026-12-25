"""Validate the full 25-format study, preserving losses and setup costs."""
import argparse
from collections import Counter
from pathlib import Path
from statistics import median

if __package__:
    from . import chain_cases as inputs, product_report as pr, two_report as tr
else:
    import chain_cases as inputs
    import product_report as pr
    import two_report as tr

require = pr.require
PRIOR = inputs.two.NAMES
HORIZONS = (1, 2, 10, 100, 1000, 0)
METRICS = ("retained_B", "arena_B", "left_insns", "fresh_insns", "read_B", "write_B",
           "fills", "bcc", "model_mispredict")


def contrast(rows, method, segmented=False):
    a = rows[method]
    b = rows[method.replace("-chain", "-two")]
    competitors = [rows[k] for k in PRIOR]
    require(a["work_B"] == b["work_B"], "different workspace")
    stream = a["table_B"] > 0 and (segmented or a["table_B"] <= 65536)
    if stream:
        change = tuple(a[k]-b[k] for k in ("fresh_insns", "read_B", "write_B"))
        require(change == tuple(x-y for x, y in zip(tr.predict(a), tr.predict(b))),
                f"wrong stream prediction: {a['case']} {method}")
    prefix = method.split("-")[0]
    main, small = rows[prefix+"-chain"], rows[prefix+"-chain-bytes"]
    for label in ("two", "two-bytes", "chain", "chain-bytes"):
        row = rows[prefix+"-"+label]
        require(tr.predict(main)[0] <= tr.predict(row)[0], "missed instruction optimum")
        require(small["retained_B"] <= row["retained_B"], "missed size optimum")
    r = {key: a[key] for key in ("suite", "case", "method", "second", "extra")}
    lo, hi = tr.strict(a, [b])
    first, last = tr.strict(a, competitors)
    r.update(stream=int(stream), first_two=lo, last_two=hi, first_21=first, last_21=last)
    for k in METRICS:
        r[k+"_delta"] = a[k]-b[k]
    for n in HORIZONS:
        suffix = str(n) if n else "fresh"
        best = min(competitors, key=lambda row: (tr.cost(row, n), row["fresh_insns"], row["method"]))
        r["best_"+suffix] = best["method"]
        r["delta_"+suffix] = tr.cost(a, n)-tr.cost(best, n)
    return r


def aggregate(suite, sample, method):
    old = method.replace("-chain", "-two")
    pairs = [(rows[method], rows[old]) for rows in sample]
    r = dict(suite=suite, method=method, cases=len(pairs),
             beyond_two=sum(a["extra"]-a["second"] for a, _ in pairs))
    for k in METRICS:
        deltas = [a[k]-b[k] for a, b in pairs]
        # Zero on both sides is unchanged. Never invent a percentage
        # if the old denominator is zero but the new counter is positive.
        gains = [1-a[k]/b[k] if b[k] else 0 for a,b in pairs if b[k] or not a[k]]
        r[k+"_win"] = sum(v < 0 for v in deltas)
        r[k+"_loss"] = sum(v > 0 for v in deltas)
        r[k+"_median_pct"] = f"{100*median(gains):.6f}" if len(gains)==len(pairs) else "undefined"
        r[k+"_worst_pct"] = f"{100*min(gains):.6f}" if len(gains)==len(pairs) else "undefined"
    for n in HORIZONS:
        r["beats_21_"+(str(n) if n else "fresh")] = sum(
            tr.cost(rows[method], n) < min(tr.cost(rows[k], n) for k in PRIOR) for rows in sample)
    return r


def render(stream, totals=inputs.TOTALS, verify=False, segmented=False):
    data = pr.read(stream, totals, inputs.NAMES)
    require(Counter(s for s, _ in data)==totals, "wrong suite sizes")
    records, costs, intervals, groups = [], [], [], []
    for suite in totals:
        if verify:
            _, tests = inputs.series(suite)
            for info, sizes in tests:
                g = data.get((suite, info["case"]))
                require(g and all(all(g[name]["fresh"][k]==v for k,v in (info | geom).items())
                                  for name, geom in sizes.items()), f"input, output or geometry {info['case']}")
        sample = []
        for s, key in sorted(data):
            if s != suite:
                continue
            rows = pr.summarize(data[s, key], inputs.NAMES)
            if s in ("shuffle", "dualscatter"):
                partner = ("chain", key.removesuffix("-shuffle")) if s == "shuffle" else (
                    "dualfar", key.replace("dualscatter", "dualfar"))
                require(partner in data and all(rows["dense"][k] == data[partner]["dense"]["fresh"][k]
                                               for k in ("m", "k", "n", "active", "nnz", "answer")),
                        "paired product changed")
            sample.append(rows)
            records.extend(rows.values())
            for name in inputs.CHAIN:
                costs.append(contrast(rows, name, segmented))
            for label, subset in (("prior", PRIOR), ("all", inputs.NAMES)):
                prices = {k: (rows[k]["left_insns"], rows[k]["fresh_insns"]) for k in subset}
                for lo, hi, name in pr.panel_cost.intervals(prices):
                    left, fresh = prices[name]
                    intervals.append(dict(suite=s, case=key, subset=label, first=lo, last=hi,
                                          method=name, left=left, fresh=fresh))
        groups.extend(aggregate(suite, sample, name) for name in inputs.CHAIN)
    return {name+".csv": pr.panel_cost.csv_report(rows)
            for name, rows in (("summary", records), ("comparison", costs), ("reuse", intervals), ("groups", groups))}


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--dir", type=Path, required=True)
    mode = p.add_mutually_exclusive_group()
    mode.add_argument("--prior", action="store_true")
    mode.add_argument("--development", action="store_true")
    p.add_argument("--verify-inputs", action="store_true")
    p.add_argument("--segmented", action="store_true", help="predict the stream beyond 4096 slots")
    p.add_argument("--check", action="store_true")
    args = p.parse_args()
    totals = inputs.DEVELOPMENT if args.development else inputs.PRIOR if args.prior else inputs.TOTALS
    with (args.dir/"unified.csv").open() as stream:
        files = render(stream, totals, args.verify_inputs, args.segmented)
    for name, contents in files.items():
        if args.check:
            require((args.dir/name).read_text()==contents, f"stale {name}")
        else:
            (args.dir/name).write_text(contents)


if __name__=="__main__":
    main()
