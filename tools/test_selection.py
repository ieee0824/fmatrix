import csv
import io
import unittest
from fractions import Fraction

from armprobe import select_report as sr, holdout_cases


class SelectionTests(unittest.TestCase):
    def test_frozen_and_holdout(self):
        reference = None
        for name in ("product-filter", "product-overlap", "product-vote", "product-holdout"):
            root = sr.DEFAULT.parent/name
            holdout = name == "product-holdout"
            sizes = holdout_cases.TOTALS if holdout else sr.pc.TOTALS
            with (root/"unified.csv").open() as raw, (root/"picks.csv").open() as picks:
                data = sr.render(raw, picks, sizes, overlap=name != "product-filter")
            for path, buf in data.items():
                self.assertEqual(buf, (root/path).read_text())
            with (root/"summary.csv").open() as stream:
                inputs = {r["case"]: r["inputs"] for r in csv.DictReader(stream)}
            self.assertEqual(len(set(inputs.values())), sum(sizes.values()))
            if reference is None:
                reference = inputs
            if holdout:
                self.assertTrue(set(reference.values()).isdisjoint(inputs.values()))
            else:
                self.assertEqual(inputs, reference)
            for row in csv.DictReader(io.StringIO(data["decisions.csv"])):
                r = {k: int(v) for k, v in row.items() if v.isdecimal()}
                self.assertEqual(r["total"]-r["lower"], r["decision"]+r["overhead"]+r["omitted"])
                self.assertEqual(r["overhead"], r["select_insns"] if r["uses"] else 0)

    def test_breakdown(self):
        with (sr.DEFAULT/"unified.csv").open() as raw, (sr.DEFAULT/"picks.csv").open() as picks:
            data = sr.render(raw, picks)
        for path, buf in data.items():
            self.assertEqual(buf, (sr.DEFAULT/path).read_text())
        cases = list(csv.DictReader(io.StringIO(data["decisions.csv"])))
        self.assertEqual(len(cases), 642)
        for row in cases:
            r = {k: int(v) for k, v in row.items() if v.isdecimal()}
            self.assertEqual(r["decision"]+r["overhead"]+r["omitted"], r["excess"])
            self.assertEqual(r["total"]-r["lower"], r["excess"])
            self.assertEqual(r["control"], min(r[k] for k in ("dense","csr","indexed")))
            if r["uses"]:
                self.assertEqual(r["overhead"], r["select_insns"])
                self.assertEqual(r["total"], r["select_insns"]+r["left_insns"]+r["uses"]*r["fresh_insns"])
            else:
                self.assertEqual(r["total"], r["fresh_insns"])
                self.assertEqual(r["overhead"], 0)
        for q in csv.DictReader(io.StringIO(data["performance.csv"])):
            focus = [r for r in cases if r["uses"] == q["uses"]]
            ratios = sorted(Fraction(int(r["total"]), int(r["lower"])) for r in focus)
            self.assertEqual(len(ratios), 107)
            self.assertEqual(float(q["median_vs_best"]), round(float(ratios[53]), 6))
            self.assertEqual(float(q["p90_vs_best"]), round(float(ratios[96]), 6))

    def test_bad_picks(self):
        with (sr.DEFAULT/"unified.csv").open() as raw, (sr.DEFAULT/"picks.csv").open() as picks:
            key = ("noise", "noise-224-001")
            g = {key: sr.pr.read(raw, sr.pc.TOTALS, sr.pc.NAMES)[key]}
            rows = [r for r in csv.DictReader(picks) if r["case"] == key[1]]
        def check(records):
            s = io.StringIO()
            out = csv.DictWriter(s, sr.HEADER)
            out.writeheader()
            out.writerows(records)
            s.seek(0)
            return sr.selections(s, g)
        self.assertEqual(len(check(rows)), 6)
        self.assertRaises(ValueError, check, rows[1:])
        self.assertRaises(ValueError, check, rows+[rows[0]])
        for k,v in (("inputs","f"*64), ("nnz","0"), ("uses","500"), ("method","invalid"),
                    ("phase","left"), ("arena_read_B","4"), ("dst_write_B","4"), ("insns","0"),
                    ("taken","100000000"), ("work_read_B","1"), ("stack_write_B","0")):
            with self.subTest(field=k):
                altered = [rows[0] | {k:v}]+rows[1:]
                self.assertRaises(ValueError, check, altered)
