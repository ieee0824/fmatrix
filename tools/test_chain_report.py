import csv
import itertools
from io import StringIO
from pathlib import Path
import random
import unittest

from armprobe import chain_report as cr


class Reference(unittest.TestCase):
    def test_tiling(self):
        rng = random.Random(543680)

        def enumerate_all(cells, stride):
            def walk(i, d, e, h, last):
                if i == len(cells):
                    f = 54*d+38*(e//4)+11*(e % 4)
                    b = 16*d+4*e
                    if h:
                        yield (26+f+7*(h-1)+13*(e > 0), b+4*(h-1)+4*(e > 0), h, d, e)
                    else:
                        yield (27+f if e else 16, b, h, d, e)
                    return
                yield from walk(i+1, d, e+cells[i], h, False)
                if i+stride <= len(cells):
                    yield from walk(i+stride, d+1, e, h+(not last), True)
            return list(walk(0, 0, 0, 0, False))

        for step in (1, 2):
            stride = 8//step
            for _ in range(100):
                cells = bytes(rng.randrange(step+1) for _ in range(stride*rng.randrange(1, 6)))
                expected = enumerate_all(cells, stride)
                for small, cap in itertools.product((False, True), (0, 1, 2)):
                    actual = cr.inputs.solve(cells, step, small, cap)
                    def score(t):
                        return (t[small], t[not small], t[2], -1 if not t[4] else (sum(cells)-t[4]) % 4)
                    limited = [v for v in expected if not cap or v[2] <= cap]
                    self.assertIn(actual, limited)
                    self.assertEqual(score(actual), min(map(score, limited)))


class Reports(unittest.TestCase):
    root = Path(__file__).resolve().parents[1]/"results"/"chain-scan"

    @classmethod
    def setUpClass(cls):
        with (cls.root/"unified.csv").open() as f:
            cls.study = cr.pr.read(f, cr.inputs.TOTALS, cr.inputs.NAMES)

    def test_replay(self):
        with (self.root/"unified.csv").open() as f:
            reports = cr.render(f)
        for name, text in reports.items():
            self.assertEqual((self.root/name).read_text(), text)
        rows = list(csv.DictReader(StringIO(reports["summary.csv"])))
        self.assertEqual(len(rows), 72*25)
        self.assertEqual(sum(int(x["m"])*int(x["n"]) for x in rows), 278100)
        for metric in ("retained_B", "fresh_insns"):
            main = next(x for x in csv.DictReader(StringIO(reports["groups.csv"]))
                        if x["suite"] == "chain" and x["method"] == "local-chain")
            self.assertGreater(float(main[metric+"_median_pct"]), 5)

    def test_reject_changed_geometry_and_counts(self):
        g = self.study["chain", "main-08-0384-00"]
        rows = cr.pr.summarize(g, cr.inputs.NAMES)
        for field in ("fresh_insns", "read_B", "write_B", "work_B", "extra"):
            new = rows["local-chain"].copy()
            new[field] += 1
            with self.assertRaises(ValueError):
                cr.contrast(rows | {"local-chain": new}, "local-chain")
        a = g["local-chain"]["fresh"]
        for field in ("extra", "retained_B", "loop_insns"):
            with self.assertRaises(ValueError):
                cr.pr.geometry(a | {field: a[field]+1})
