#!/usr/bin/env python3
"""Post-hoc load diagnostics. Does not change any timing decision."""
import argparse
import statistics
import report as star

pairs = star.pairs


def reference(s):
    return pairs.pair(s["pre_ns"], s["post_ns"]) / s["probe_reps"]


def outside(x):
    return not 1/1.05 <= x <= 1.05


def diagnostics(cases, seed):
    runs = pairs.load_schedule(star.BASE / "raw" / f"product-{seed}.csv.gz",
                               "product", seed, cases, star.roster(cases, "product"), 12)
    for (case, n), methods in runs.items():
        a, b = methods["duplicate"], methods["mixed"]
        level = statistics.median(s[k]/s["probe_reps"] for row in methods.values() for s in row
                                  for k in ("pre_ns", "post_ns"))
        kept = pairs.good_indices(a, b)
        off = norm = 0
        for i in kept:
            t = [pairs.time_per(b[j], "wall") / pairs.time_per(a[j], "wall")
                 for j in (i, i+1)]
            ref = [reference(b[j]) / reference(a[j]) for j in (i, i+1)]
            off += outside(pairs.pair(*t))
            norm += outside(pairs.pair(*t) / pairs.pair(*ref))
        times = pairs.times(b)
        yield dict(series=seed, job=b[0]["job"], case=case, n=n, probe_ns=level,
                   mixed_ns=times["wall"], mixed_thread_ns=times["thread"],
                   kept=len(kept), outside=off, outside_normalized=norm,
                   accepted=int(pairs.guard(methods, "mixed")))


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--check", action="store_true")
    args = ap.parse_args()
    d = star.inventory()
    runs = [sorted(diagnostics(d, seed), key=lambda r: r["job"]) for seed in star.SEEDS]
    all_rows = runs[0] + runs[1]
    pairs.emit(all_rows, star.BASE / "diagnostics.csv", args.check)
    for group in (runs[0][:20], runs[0][20:], runs[1]):
        probe = [x["probe_ns"]/1000 for x in group]
        print(group[0]["series"], group[0]["job"], "through", group[-1]["job"],
              "probe_us", round(min(probe), 2), round(max(probe), 2),
              {k: sum(x[k] for x in group) for k in
               ("kept", "outside", "outside_normalized", "accepted")})
    again = {(x["case"], x["n"]): x for x in runs[1]}
    for col in ("probe_ns", "mixed_ns", "mixed_thread_ns"):
        print(col, statistics.median(again[x["case"], x["n"]][col]/x[col]
                                     for x in runs[0][:20]))


if __name__ == "__main__":
    main()
