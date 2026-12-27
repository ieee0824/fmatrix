"""Post-hoc diagnostics against the shortest timed control and all named controls.

The minimum is descriptive only. The count of wins is a conjunction
of independently recorded paired decisions with fixed comparators.
"""
from argparse import ArgumentParser
from collections import defaultdict
from decimal import Decimal

from armprobe.report import require
from row_compact import read
from row_family_report import STUDIES, measure, strata
from row_order import output
import scan_common

CONTROLS = {
    "translate": " ".join(STUDIES["translate"][0].CONTROLS),
    "priced": " ".join(STUDIES["priced"][0].CONTROLS),
    "fence": " ".join(STUDIES["fence"][0].CONTROLS),
    "paint": " ".join(STUDIES["paint"][0].CONTROLS),
    "routes": " ".join(STUDIES["routes"][0].CONTROLS),
    "partial": " ".join(STUDIES["partial"][0].CONTROLS),
    "colex": " ".join(STUDIES["colex"][0].CONTROLS),
    "mirror": " ".join(STUDIES["mirror"][0].CONTROLS),
    "shelf": " ".join(STUDIES["shelf"][0].CONTROLS),
    "overlay": " ".join(STUDIES["overlay"][0].CONTROLS),
    "ragged": " ".join(STUDIES["ragged"][0].CONTROLS),
    "tail": " ".join(STUDIES["tail"][0].CONTROLS),
    "biaxis": " ".join(STUDIES["biaxis"][0].CONTROLS),
    "inside": " ".join(STUDIES["inside"][0].CONTROLS),
    "radix": " ".join(STUDIES["radix"][0].CONTROLS),
    "axis": " ".join(STUDIES["axis"][0].CONTROLS),
    "digits": " ".join(STUDIES["digits"][0].CONTROLS),
    "cartesian": " ".join(STUDIES["cartesian"][0].CONTROLS),
    "livecut": "dense ones-or-csr direct panel-byte lut4 lut8",
    "recut": "dense ones-or-csr direct panel-byte lut4 lut8 unit-many unit-two",
    "coltree": "dense ones-or-csr direct panel-byte lut4 lut8",
    "blockfix": "slots wide5 nine16 nine24 gap16 gap24",
    "lineage": "dense direct8 panel-byte panel-four three few sparse3 sparsefew bytes3 bytesfew",
    "joint": "dense direct16 quota5 quota6 local6 circle match-one natural",
    "code16": "dense csr ones-or-csr slots flat5 wide5",
    "suffix": "slots wide5 side16 byte24",
}


def report(key):
    module = STUDIES[key][0]
    controls = CONTROLS[key].split()
    require(len(set(controls)) == len(controls) and set(controls) <= set(module.NAMES), "bad controls")
    root = scan_common.folder("row-"+key, True)
    runs = []
    for folder in (root, root/"repeat"):
        rows = read(folder/"timings.csv")
        table = {(r["case"], r["method"]): (Decimal(r["time_ns"]), int(r["total_B"])) for r in rows}
        require(len(table) == len(rows), "duplicate time")
        runs.append(table)
    decisions = {}
    for r in read(root/"paired.csv"):
        a, b, d = r["method"], r["reference"], r["decision"]
        rev = {"faster": "slower", "slower": "faster", "reversal": "reversal", "unresolved": "unresolved"}
        decisions[r["case"], a, b] = d
        decisions[r["case"], b, a] = rev[d]
    refs = module.archive()
    for label in module.NAMES:
        if label in controls:
            continue
        buckets = defaultdict(list)
        for name, r in refs.items():
            winners = [min(controls, key=lambda b: table[name, b][0]) for table in runs]
            ratios = [table[name, b][0]/table[name, label][0] for b, table in zip(winners, runs, strict=True)]
            sizes = [Decimal(table[name, label][1])/table[name, b][1] for b, table in zip(winners, runs, strict=True)]
            decision = {decisions[name, label, b] for b in controls}
            win, loss = decision == {"faster"}, "slower" in decision
            small = all(runs[0][name, label][1] < runs[0][name, b][1] for b in controls)
            for bucket in strata(key, r):
                buckets[bucket].append((*ratios, *sizes, win, loss, small, winners[0] != winners[1]))
        for (axis, group), cells in sorted(buckets.items()):
            p, q, s, t, win, loss, small, switched = zip(*cells, strict=True)
            yield dict(method=label, axis=axis, group=group, n=len(cells), speed1=measure(p), speed2=measure(q),
                       storage1=measure(s), storage2=measure(t), all_faster=sum(win), any_slower=sum(loss),
                       other=len(cells)-sum(win)-sum(loss), all_smaller=sum(small),
                       all_both=sum(a and b for a, b in zip(win, small, strict=True)), changed=sum(switched))


if __name__ == "__main__":
    ap = ArgumentParser(description=__doc__)
    ap.add_argument("key", choices=CONTROLS)
    ap.add_argument("--check", action="store_true")
    args = ap.parse_args()
    output(STUDIES[args.key][0].ROOT/"controls.csv", report(args.key), args.check)
