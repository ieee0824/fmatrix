"""Count repeated operands separately from the number of measured products."""
import argparse
from collections import Counter

from armprobe.report import require
from chain_native import csv_text
import contest_common as cm
import contest_native as bench
from repeat_controls import STUDIES, unique


PATH = cm.RESULTS/"chain-study-counts.csv"


def totals():
    studies = STUDIES+("guard", "cursor")
    require(set(studies) == set(bench.SEEDS), "incomplete study list")
    counts = Counter()
    all_problems = Counter()
    for i, mode in enumerate(studies):
        refs = bench.archive(mode)
        problems = {problem for problem, _ in unique(refs)}
        guest, host = (len(bench.names(mode, native)) for native in (False, True))
        n = len(refs)
        outputs = sum(int(r["m"])*int(r["n"]) for r in refs.values())
        part = dict(cases=n, guest_products=guest*n, guest_outputs=guest*outputs,
                    host_products=host*n, host_outputs=host*outputs,
                    batches=bench.WINDOWS*bench.PAIRS*2*host*n)
        yield dict(study=mode, unique=len(problems), in_previous=len(problems & all_problems.keys()),
                   in_multiple="NA", **part)
        counts.update(part)
        all_problems.update(problems)
        if i+1 in (len(STUDIES), len(studies)):
            yield dict(study="total-"+str(i+1), unique=len(all_problems), in_previous="NA",
                       in_multiple=sum(n > 1 for n in all_problems.values()), **counts)


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--check", action="store_true")
    args = p.parse_args()
    data = csv_text(list(totals()))
    if args.check:
        require(PATH.read_text() == data, "study counts changed")
    else:
        PATH.write_text(data)


if __name__ == "__main__":
    main()
