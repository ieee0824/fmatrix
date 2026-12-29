"""Replay the complete ARM products across work offsets and replacement policies."""
from argparse import ArgumentParser
from statistics import median
from types import SimpleNamespace

from armprobe.report import require
from row_compact import read
from row_order import output
import row_gap_arm as gap
import row_states_arm as trace


METHODS = ("wide-dag", "front", "middle", "back", "ranked", "middle-rank")
PAIRS = ("middle/front back/front ranked/front middle-rank/ranked middle-rank/middle"
         " middle/wide-dag middle-rank/wide-dag").split()


def details(inputs, samples, pairs):
    for case in inputs:
        for pair in pairs:
            method, reference = pair.split("/")
            for policy, seeds in trace.MODES.items():
                a, b = (samples.groups[case, k, policy] for k in (method, reference))
                for j, metric in enumerate(trace.METRICS):
                    diff = [x-y for x, y in zip(a[j::3], b[j::3], strict=True)]
                    require(len(diff) == seeds*128, "paired cache rows")
                    yield dict(case=case, method=method, reference=reference, policy=policy, metric=metric,
                               n=len(diff), lower=sum(d < 0 for d in diff), same=diff.count(0),
                               higher=sum(d > 0 for d in diff), minimum=min(diff), median=median(diff),
                               maximum=max(diff))


def run(args, *, experiment, suite, inputs, methods, pairs, on_trace=None):
    folder = suite.ROOT/"cache"
    rows = read(suite.ROOT/"arm/counts.csv")
    counts = {(r["case"], r["phase"], r["method"]): r for r in rows}
    require(len(rows) == len(counts), "duplicate count")
    if args.offline:
        seen = read(folder/"traces.csv")
        samples = trace.Samples(inputs, methods)
        samples.load(folder/"samples.csv.gz")
    else:
        fresh, seen, samples = trace.measure(inputs, methods=methods, replay=True, experiment=experiment,
                                             roster=suite.NAMES, layout=gap.peel.sf.corpus.signed.shape,
                                             on_trace=on_trace)
        require(len(fresh) == len(inputs)*len(methods)*2, "ARM roster")
        for key, r in fresh.items():
            require({k: str(v) for k, v in r.items()} == counts[key], f"ARM counts changed {key}")
    summary, deltas = trace.summarize(inputs, counts, seen, samples, pairs=pairs)
    if not args.check:
        folder.mkdir(exist_ok=True)
    samples.save(folder/"samples.csv.gz", args.check)
    for stem, data in (("traces", seen), ("summary", summary), ("deltas", deltas),
                       ("paired", details(inputs, samples, pairs))):
        output(folder/(stem+".csv"), data, args.check)
    print(len(seen), "traces,", samples.count, "cache replays")


def options(description):
    ap = ArgumentParser(description=description)
    ap.add_argument("--offline", action="store_true", help="verify saved samples without QEMU")
    ap.add_argument("--check", action="store_true", help="compare to archived files without overwriting")
    return ap.parse_args()


def main():
    args = options(__doc__)
    jobs = gap.jobs_for(SimpleNamespace(smoke=False, offline=True, saved=False, check=True))
    # Removing intervening fixtures changes the input addresses and
    # invalidates zero-shift comparisons against the original counters.
    run(args, experiment="gap", suite=gap, inputs=jobs, methods=METHODS, pairs=PAIRS)


if __name__ == "__main__":
    main()
