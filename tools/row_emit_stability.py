"""Describe sensitivity of each prespecified ratio to any single timing window.

The primary estimate and decision in paired.csv retain every batch.
No attempt to redetermine significance using incomplete schedules.
"""
from argparse import ArgumentParser
from statistics import median

from armprobe.report import require
import chain_native_report
import contest_native_report
from row_order import output
import row_emit
import scan_common

KEYS = ("pair17/overlay17 chain17/pair17 star17/chain17 star17/pair17 pairfixed/fixed18 "
        "pairlookup/lookup17 pair18/join18 star17/pairfixed star17/pairlookup star17/short2").split()


def describe(mode="row-emit", refs=None, keys=KEYS):
    if refs is None:
        refs = row_emit.archive()
    root = scan_common.folder(mode, True)
    for trial, folder in enumerate((root, root/"repeat"), 1):
        cases = contest_native_report.load(folder, refs, mode=mode)
        for pair in keys:
            a, b = pair.split("/")
            groups = []
            for windows in cases.values():
                require(len(windows) == 4, "complete four-window schedule")
                groups.append([[chain_native_report.ns(block[j, 0][b])*chain_native_report.ns(block[j, 1][b]) /
                                (chain_native_report.ns(block[j, 0][a])*chain_native_report.ns(block[j, 1][a]))
                                for j in range(6)] for block in windows])
            for skip in (-1, *range(4)):
                ratios = [median(x**0.5 for i, w in enumerate(blocks) if i != skip for x in w) for blocks in groups]
                yield dict(trial=trial, method=a, reference=b, omitted="none" if skip < 0 else skip,
                           cases=len(ratios), speed=f"{median(ratios):.8f}",
                           above=sum(r >= 1.05 for r in ratios), below=sum(r <= 1/1.05 for r in ratios))


if __name__ == "__main__":
    arg = ArgumentParser(description=__doc__)
    arg.add_argument("--check", action="store_true")
    output(row_emit.ROOT/"windows.csv", describe(), arg.parse_args().check)
