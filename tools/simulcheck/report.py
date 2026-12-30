"""Validate all six-product calls with the existing two-series rules."""
import argparse
from pathlib import Path
import sys

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
from starbench.study_report import Study, pairs


class Simultaneous(Study):
    def roster(self, cases, phase):
        pairs.require(phase == "product", phase)
        return {(c, int(v["dense"]["n"])): set(v) | {"duplicate"} for c, v in cases.items()}


def main():
    p = argparse.ArgumentParser()
    p.add_argument("--check", action="store_true")
    args = p.parse_args()
    base = pairs.ROOT / "results" / "simulcheck"
    names = ["dense", "pan", "radix", "bits", "blas32"]
    cases = {}
    audit = pairs.table(base / "audit.csv")
    pairs.require(len(audit) == 2 * len(names), "audit size")
    for j, r in enumerate(audit):
        side = ("96", "128")[j // len(names)]
        name = names[j % len(names)]
        key = "six-" + side
        pairs.require(r == dict(case=key, group="ternary", m=side, k=side, n=side,
                                method=name, batch="false", cap="0"), r)
        cases.setdefault(key, {})[name] = r
    controls = {"bits", "dense", "blas32"}
    study = Simultaneous(base, "simul", (55301, 55302), "radix", set(names),
                         {"primary": ({"radix", "pan"}, controls)}, set())
    for name, rows in study.analyze(cases, "product", False):
        pairs.emit(rows, base / f"product_{name}.csv", args.check)


if __name__ == "__main__":
    main()
