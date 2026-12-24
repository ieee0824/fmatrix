import csv
from io import StringIO
from pathlib import Path
import random
import unittest

from armprobe import two_report as tr


class TwoReportTests(unittest.TestCase):
    root = Path(__file__).resolve().parents[1]/"results"/"product-two"

    def test_strict(self):
        rng = random.Random(1178)
        def sample():
            return {"left_insns": rng.randrange(1, 50), "fresh_insns": rng.randrange(1, 20)}
        for _ in range(1200):
            new = sample()
            other = [sample() for _ in range(1+rng.randrange(6))]
            lo, hi = tr.strict(new, other)
            # Every finite crossing here is at or below 49.
            for r in range(1, 55):
                self.assertEqual(bool(lo and lo <= r and (not hi or r <= hi)),
                                 all(tr.cost(new, r) < tr.cost(x, r) for x in other))

    def test_reports(self):
        with (self.root/"unified.csv").open() as raw:
            files = tr.render(raw)
        for name, data in files.items():
            self.assertEqual(data, (self.root/name).read_text())
        report = list(csv.DictReader(StringIO(files["groups.csv"])))
        self.assertEqual(len(report), 40)
        primary = next(r for r in report if r["method"] == "local-two" and r["suite"] == "dualfar")
        self.assertEqual(int(primary["cases"]), 8)
        self.assertEqual(int(primary["second"]), 328)
        for field in ("retained_B", "fresh_insns"):
            self.assertGreaterEqual(float(primary[field+"_median_pct"]), 5)
        rows = list(csv.DictReader(StringIO(files["summary.csv"])))
        self.assertEqual(sum(int(r["m"])*int(r["n"]) for r in rows), 6829*21)

    def test_bad_counter(self):
        with (self.root/"unified.csv").open() as raw:
            groups = tr.pr.read(raw, tr.inputs.TOTALS, tr.inputs.NAMES)
        _, case = next(iter(groups.items()))
        rows = tr.pr.summarize(case, tr.inputs.NAMES)
        for field in ("fresh_insns", "read_B", "write_B", "work_B"):
            altered = rows["local-two"].copy()
            altered[field] += 1
            with self.subTest(field=field), self.assertRaises(ValueError):
                tr.comparison(rows | {"local-two": altered}, "local-two")
        z = case["local-two"]["fresh"]
        for field in ("second", "mixed", "loop_insns", "retained_B"):
            with self.subTest(field=field), self.assertRaises(ValueError):
                tr.pr.geometry(z | {field: z[field]+1})
