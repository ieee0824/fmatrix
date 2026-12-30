#!/usr/bin/env python3
"""Structural checks, matched timing decisions and a separate setup estimate."""
import argparse
import math
from pathlib import Path

from metadata import BASE, BLAS, audit, cases, expected, pairs, require
from starbench.study_report import Study

CONTROL = {"dense", "csr", "dense8", "ddc4zero", "csc", "binary", "stream", "path", "hamming", "signed"}
COMPARE = {"refit", "packed", "unit", "exact", "guess", "known", "blind", "groups", "basis"}
MAIN = {"unit", "guess", "exact", "blind"}
UNAIDED = CONTROL | BLAS | (COMPARE - {"known", "groups", "basis"})
GROUPS = {
    "primary": ({"unit"}, CONTROL),
    "reference": ({"unit"}, CONTROL | BLAS),
    "dense": (MAIN, {"dense"}),
    "float": (MAIN, BLAS),
    "hamming": (MAIN, {"hamming", "signed"}),
    "pack": ({"packed"}, {"refit"}),
    "price": ({"unit"}, {"packed"}),
    "accuracy": ({"exact"}, {"unit"}),
    "partitions": ({"guess"}, {"unit"}),
    "given": ({"known"}, {"guess"}),
    "nested": ({"basis"}, {"groups"}),
    "blind": ({"blind"}, CONTROL | BLAS),
    "all": (MAIN, UNAIDED),
}


class OrbitStudy(Study):
    def roster(self, data, phase):
        return expected(phase)

    def recovery(self, tables):
        prod = {(x["case"], x["n"], x["method"]): x for x in tables["product_times"]}
        setup = {(x["case"], x["method"]): x for x in tables["setup_times"]}
        probes = {(x["case"], x["method"], x["reference"]): x for x in tables["setup_paired"]}
        for p in tables["product_paired"]:
            c, n, a, b = (p[k] for k in ("case", "n", "method", "reference"))
            if a not in self.compare or (c, a) not in setup:
                continue
            row = {k: p[k] for k in ("case", "group", "m", "k", "n", "method", "reference", "result")}
            usable = p["result"] == "faster"
            limits = []
            st = setup[c, a]
            for i in ("1", "2"):
                ok = (st["guard"+i] and st["window"+i] and st["kept"+i] >= 6 and
                      (b in self.free or probes[c, a, b]["kept"+i] >= 6))
                row["setup_check"+i] = int(ok)
                usable = usable and ok
                for clock in ("wall", "wall_stable"):
                    time = clock+i
                    left, right = prod[c, n, a][time], prod[c, n, b][time]
                    ta, tb = st[time], 0 if b in self.free else setup[c, b][time]
                    valid = None not in (left, right, ta, tb)
                    gain, delta = (right-left, ta-tb) if valid else (None, None)
                    row["saved_"+time] = gain
                    row["extra_"+time] = delta
                    hit = None
                    if valid and gain > 0:
                        hit = max(1, math.floor(delta/gain)+1)
                        limits.append(hit)
                    else:
                        usable = False
                    row["repeat_"+time] = hit
            row["supported"] = int(usable)
            row["repeat"] = max(limits) if usable else None
            yield row


STUDY = OrbitStudy(BASE, "orbit", (55301, 55302), "unit", COMPARE, GROUPS, {"dense"})


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--out", type=Path, default=BASE)
    parser.add_argument("--inputs", type=Path, default=BASE, help="audit and count CSV directory")
    parser.add_argument("--from-build", action="store_true")
    parser.add_argument("--check", action="store_true")
    parser.add_argument("--counts", action="store_true")
    parser.add_argument("--phase", choices=("setup", "product"))
    args = parser.parse_args()
    data = cases(args.inputs)
    tables = {}
    for phase in ("product", "setup"):
        if args.phase and args.phase != phase:
            continue
        audit(pairs.table(args.inputs / f"audit-{phase}.csv"), phase)
        roster = expected(phase)
        print(phase, len(roster), "jobs", 48 * sum(map(len, roster.values())), "observations")
        if args.counts:
            continue
        for label, rows in STUDY.analyze(data, phase, args.from_build):
            key = phase + "_" + label
            tables[key] = rows
            pairs.emit(rows, args.out / f"{key}.csv", args.check)
    if not args.counts and not args.phase:
        pairs.emit(list(STUDY.recovery(tables)), args.out / "recovery.csv", args.check)


if __name__ == "__main__":
    main()
