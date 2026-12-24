"""Check 21 products, predict row costs, and price strict improvements by reuse."""
import argparse
from collections import Counter
from pathlib import Path
from statistics import median

if __package__:
    from . import product_report as pr, two_cases as inputs
else:
    import product_report as pr
    import two_cases as inputs

require = pr.require
OLD = inputs.patch_cases.NAMES
HORIZONS = (1, 2, 10, 100, 1000, 0)


def predict(r):
    h, j, k = r["dense_segments"], r["mixed"], r.get("extra", r["second"])
    insns = r["loop_insns"]-h+j-3*k
    # Fixed costs are relative to the nonempty all-indexed row.
    reads = 36*(r["dense_pairs"]//8)+5*r["records"]-2*h+5*j+2*k
    writes = 2*j+k
    panels = (r["n"]+3)//4
    return (panels*insns, 4*panels*reads, 4*panels*writes)


def cost(r, n):
    return r["left_insns"]+n*r["fresh_insns"] if n else r["fresh_insns"]


def strict(new, controls):
    """Positive integer r for which new is strictly cheaper than every control.

    Return (0,0) for no such r, and (lo,0) if unbounded above.
    """
    lo, hi = 1, 0
    for other in controls:
        slope = other["fresh_insns"]-new["fresh_insns"]
        delta = new["left_insns"]-other["left_insns"]
        if slope > 0:
            lo = max(lo, delta//slope+1)
        elif slope < 0:
            upper = (delta+1)//slope
            if upper < lo:
                return 0, 0
            hi = min(hi or upper, upper)
        elif delta >= 0:
            return 0, 0
    return (0, 0) if hi and hi < lo else (lo, hi)


def comparison(rows, method):
    old = rows[method.replace("-two", "-patch")]
    new = rows[method]
    controls = [rows[x] for x in OLD]
    require(old["work_B"] == new["work_B"], "workspace increased")
    one = 0 < old["table_B"] <= 65536
    change = tuple(new[k]-old[k] for k in ("fresh_insns", "read_B", "write_B"))
    if one:
        require(change == tuple(x-y for x, y in zip(predict(new), predict(old))),
                f"wrong stream prediction {new['case']} {method}")
    lo, hi = strict(new, [old])
    first, last = strict(new, controls)
    r = {k: new[k] for k in ("suite", "case", "method", "second")}
    r.update(stream=int(one), first_old=lo, last_old=hi, first_17=first, last_17=last)
    for k in ("retained_B", "arena_B", "left_insns", "fresh_insns", "read_B", "write_B",
              "fills", "bcc", "model_mispredict"):
        r[k+"_delta"] = new[k]-old[k]
    for n in HORIZONS:
        label = str(n) if n else "fresh"
        best = min(controls, key=lambda q: (cost(q, n), q["fresh_insns"], q["method"]))
        r["best_"+label] = best["method"]
        r["delta_"+label] = cost(new, n)-cost(best, n)
    return r


def render(stream, development=False, verify_inputs=False, addresses=False):
    totals = inputs.DEVELOPMENT if development else inputs.ADDRESSES if addresses else inputs.TOTALS
    groups = pr.read(stream, totals, inputs.NAMES)
    require(Counter(s for s, _ in groups) == totals, "wrong suite count")
    lines, comparisons, spans, report = [], [], [], []
    for suite in totals:
        if verify_inputs:
            _, tests = inputs.series(suite)
            for meta, sizes in tests:
                key = suite, meta["case"]
                require(key in groups, "missing input")
                for name, layout in sizes.items():
                    require(all(groups[key][name]["fresh"][k] == v for k, v in (meta | layout).items()),
                            f"independent geometry {key} {name}")
        sample = []
        for s, case in sorted(groups):
            if s != suite:
                continue
            rows = pr.summarize(groups[s, case], inputs.NAMES)
            if addresses:
                base, sep, suffix = case.rpartition("-at")
                require(sep and suffix in ("0", "1", "2", "3"), "bad address")
                for off in range(4):
                    key = s, base+f"-at{off}"
                    require(key in groups, "missing offset")
                    for name in inputs.NAMES:
                        ref = groups[key][name]["fresh"]
                        require(all(rows[name][k] == ref[k] for k in pr.META+pr.GEOMETRY+["mixed", "second"]
                                    if k != "case"), "offset changed data or representation")
                        if name in pr.RANGES:
                            require(rows[name]["fresh_insns"] == ref["insns"], "offset changed packed multiply")
            if s in ("dualscatter", "islands", "public", "permutations"):
                if s == "dualscatter":
                    partner = "dualfar", case.replace("dualscatter", "dualfar")
                else:
                    partner = s, case.removesuffix("-shuffle") if case.endswith("-shuffle") else case+"-shuffle"
                require(partner in groups, "missing permuted operand")
                require(all(rows["dense"][k] == groups[partner]["dense"]["fresh"][k]
                            for k in ("m", "k", "n", "nnz", "active", "answer")), "different permutation product")
            lines.extend(rows.values())
            sample.append(rows)
            for name in inputs.TWO:
                comparisons.append(comparison(rows, name))
            for label, subset in [("control", pr.CONTROL), ("old", OLD), ("two", inputs.TWO), ("all", inputs.NAMES)]:
                prices = {name: (rows[name]["left_insns"], rows[name]["fresh_insns"]) for name in subset}
                for lo, hi, method in pr.panel_cost.intervals(prices):
                    left, fresh = prices[method]
                    spans.append(dict(suite=s, case=case, subset=label, first=lo, last=hi,
                                      method=method, left=left, fresh=fresh))
        for name in inputs.TWO:
            prior = name.replace("-two", "-patch")
            pairs = [(rows[name], rows[prior]) for rows in sample]
            r = dict(suite=suite, method=name, cases=len(pairs),
                     second=sum(new["second"] for new, _ in pairs))
            for field in ("retained_B", "left_insns", "fresh_insns", "fills"):
                delta = [new[field]-old[field] for new, old in pairs]
                # A shared all-zero plan has no retained arrays on either
                # side. Count that unchanged pair as zero reduction.
                require(all(old[field] or not new[field] for new, old in pairs), f"zero baseline {field}")
                gains = [1-new[field]/old[field] if old[field] else 0.0 for new, old in pairs]
                r[field+"_win"] = sum(d < 0 for d in delta)
                r[field+"_loss"] = sum(d > 0 for d in delta)
                r[field+"_median_pct"] = f"{100*median(gains):.6f}"
                r[field+"_worst_pct"] = f"{100*min(gains):.6f}"
            for n in HORIZONS:
                r["beats_17_"+(str(n) if n else "fresh")] = sum(
                    cost(rows[name], n) < min(cost(rows[m], n) for m in OLD) for rows in sample)
            report.append(r)
    return {f+".csv": pr.panel_cost.csv_report(data) for f, data in [
        ("summary", lines), ("reuse", spans), ("comparison", comparisons), ("groups", report)]}


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--dir", type=Path, required=True)
    family = p.add_mutually_exclusive_group()
    family.add_argument("--development", action="store_true")
    family.add_argument("--addresses", action="store_true")
    p.add_argument("--check", action="store_true")
    p.add_argument("--verify-inputs", action="store_true")
    args = p.parse_args()
    with (args.dir/"unified.csv").open() as stream:
        result = render(stream, args.development, args.verify_inputs, args.addresses)
    for name, buf in result.items():
        target = args.dir/name
        if args.check:
            require(target.read_text() == buf, f"stale {name}")
        else:
            target.write_text(buf)


if __name__ == "__main__":
    main()
