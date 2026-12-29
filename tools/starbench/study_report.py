"""Validation and paired decisions shared by fixed-input studies."""
import argparse
import math
import sys
from dataclasses import dataclass
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
from sumbench import report as pairs, window


@dataclass(frozen=True)
class Study:
    base: Path
    prefix: str
    seeds: tuple
    anchor: str
    compare: set
    groups: dict
    free: set

    def roster(self, cases, phase):
        expected = {}
        for case, plans in cases.items():
            methods = {"duplicate"}
            if plans["dense"]["fp64"] == "true":
                methods.add("blas")
            if phase == "setup":
                expected[case, 0] = methods | (set(plans)-self.free)
            else:
                for n in (1, 4):
                    expected[case, n] = methods | {m for m, p in plans.items() if p["known"] != "1"}
        return expected

    def analyze(self, cases, phase, plain):
        expected = self.roster(cases, phase)

        def source(seed, tail=""):
            stem = f"{phase}-{seed}{tail}.csv"
            if plain:
                return pairs.ROOT / "build" / f"{self.prefix}{seed//100}-{stem}"
            return self.base / "raw" / (stem + ".gz")

        runs = [pairs.load_schedule(source(seed), phase, seed, cases, expected, 12) for seed in self.seeds]
        windows, checks = window.check([source(s, "-window") for s in self.seeds], runs, phase, self.seeds, self.anchor)
        yield "windows", windows
        t, p, _ = pairs.summarize(cases, runs, phase, self.anchor, self.compare, set())
        yield "times", window.screen(t, checks)
        yield "paired", window.screen(p, checks)
        if phase == "product":
            for key, (methods, refs) in self.groups.items():
                rows = pairs.summarize(cases, runs, phase, self.anchor, methods, refs)[2]
                yield key, window.screen([r for r in rows if r["method"] in methods], checks)

    def recovery(self, tables):
        product = {(x["case"], x["n"], x["method"]): x for x in tables["product_times"]}
        setup = {(x["case"], x["method"]): x for x in tables["setup_times"]}
        checks = {(x["case"], x["method"], x["reference"]): x for x in tables["setup_paired"]}
        for p in tables["product_paired"]:
            c, n, a, b = (p[k] for k in ("case", "n", "method", "reference"))
            if a not in self.compare or (c, a) not in setup or b == "blas":
                continue
            out = {k: p[k] for k in ("case", "m", "n", "method", "reference", "result")}
            st = setup[c, a]
            supported = p["result"] == "faster"
            hit = {}
            for i in ("1", "2"):
                key = "wall"+i
                delta = st[key] - (0 if b in self.free else setup[c, b][key])
                gain = product[c, n, b][key] - product[c, n, a][key]
                ok = (st["window"+i] and st["guard"+i] and st["kept"+i] >= 6 and
                      (b in self.free or checks[c, a, b]["kept"+i] >= 6))
                out["setup_check"+i] = int(ok)
                out["extra_ns"+i] = delta
                out["saved_ns"+i] = gain
                supported = supported and ok and gain > 0
                if gain > 0:
                    hit[i] = max(1, math.floor(delta/gain)+1)
            out["supported"] = int(supported)
            for i in ("1", "2"):
                out["repeat"+i] = hit[i] if supported else ""
            yield out

    def run(self, cases):
        ap = argparse.ArgumentParser()
        ap.add_argument("--out", type=Path)
        ap.add_argument("--counts", action="store_true")
        ap.add_argument("--check", action="store_true")
        ap.add_argument("--from-build", action="store_true")
        ap.add_argument("--phase", choices=("product", "setup"))
        args = ap.parse_args()
        if args.out is None:
            args.out = self.base
        if args.counts:
            for phase in ("product", "setup"):
                expected = self.roster(cases, phase)
                print(phase, len(expected), 48*sum(map(len, expected.values())))
            return
        tables = {}
        for phase in ("product", "setup"):
            if args.phase and phase != args.phase:
                continue
            for label, rows in self.analyze(cases, phase, args.from_build):
                key = phase + "_" + label
                tables[key] = rows
                pairs.emit(rows, args.out / f"{key}.csv", args.check)
        if not args.phase:
            pairs.emit(list(self.recovery(tables)), args.out / "recovery.csv", args.check)
