import csv
import io
import random
import unittest

from armprobe import periodic_cases as cases, periodic_report as report


class PeriodicTests(unittest.TestCase):
    def test_reference(self):
        rng = random.Random(77)
        for k in range(1, 120):
            for _ in range(5):
                x, y = cases.make(rng, k, 8), cases.make(rng, k, 7, rng.randrange(-k, k))
                expected = sum(a*b for a, b in zip(x.expand(3*k), y.expand(3*k)))
                self.assertEqual(expected, cases.reference(x, y, 3*k))

    def test_summary(self):
        path = report.DEFAULT
        with (path / "unified.csv").open() as f:
            rows = list(csv.DictReader(f))
            self.assertEqual(len(rows), 348)
            self.assertEqual(sum(int(r["m"])*int(r["n"]) for r in rows), 6177)
            f.seek(0)
            result = report.render(f, complete=True)
        self.assertEqual((path / "summary.csv").read_text(), result)

    def test_bad_rows(self):
        with (report.DEFAULT / "unified.csv").open() as f:
            rows = [r for r in csv.DictReader(f) if r["case"] == "width-016384-12"]

        def render(source):
            f = io.StringIO()
            w = csv.DictWriter(f, list(rows[0]))
            w.writeheader()
            w.writerows(source)
            f.seek(0)
            return report.render(f)
        render(rows)
        self.assertRaises(ValueError, render, rows[:-1])
        self.assertRaises(ValueError, render, rows+rows[:1])
        for field in ("inputs", "answers", "retained_B", "arena_B", "work_B", "prep_insns", "k",
                      "max_d", "method", "dst_write_B", "bcc", "taken", "prep_l1_rmiss"):
            with self.subTest(field=field):
                sample = [r.copy() for r in rows]
                next(r for r in sample if r["method"] == "sweep")[field] = "999999999"
                self.assertRaises(ValueError, render, sample)
        sample = [r.copy() for r in rows]
        next(r for r in sample if r["method"] == "wide")["insns"] = "999999"
        self.assertRaises(ValueError, render, sample)

    def test_common_order(self):
        path = report.WALK
        with (path / "unified.csv").open() as f:
            rows = list(csv.DictReader(f))
            self.assertEqual(len(rows), 619)
            self.assertEqual(sum(int(r["m"])*int(r["n"]) for r in rows), 7874)
            f.seek(0)
            result = report.render(f, complete=True, walk=True)
        self.assertEqual((path / "summary.csv").read_text(), result)
        old = {}
        with (report.DEFAULT / "unified.csv").open() as f:
            for r in csv.DictReader(f):
                old[r["case"], r["method"]] = r
        for r in rows:
            if r["suite"] in cases.SUITES and r["method"] != "walk":
                v = old.pop((r["case"], r["method"]))
                for field in report.run.META:
                    self.assertEqual(r[field], v[field])
        self.assertFalse(old)
        for p in cases.walk_examples("splits"):
            size, sign = map(int, p.name.removeprefix("split-").split("-", 1))
            order = report.common_order(p)
            self.assertEqual((order["cycles"], order["left_step"], order["right_step"]),
                             (size, size, size*sign))
            self.assertEqual(order["boundary_cost"], size*48)

    def test_selector(self):
        path = report.SELECT
        with (path / "unified.csv").open() as f:
            rows = list(csv.DictReader(f))
            self.assertEqual(len(rows), 840)
            self.assertEqual(sum(int(r["m"])*int(r["n"]) for r in rows), 4584)
            f.seek(0)
            buf = report.render(f, complete=True, select=True)
        self.assertEqual((path / "summary.csv").read_text(), buf)
        self.assertFalse(any(int(r["work_B"]) for r in rows if r["method"] == "zero"))
        outputs = list(csv.DictReader(io.StringIO(buf)))
        for sample in cases.SELECT_SUITES:
            for p in cases.selection_examples(sample):
                rec = {r["method"]: r for r in outputs if r["case"] == p.name}
                for field, avail in [("best", ["walk", "sweep", "pairs"]),
                                     ("best_zero", ["walk", "pairs"])]:
                    fastest = min(int(rec[v]["mul"]) for v in avail)
                    for z in rec.values():
                        self.assertIn(z[field], avail)
                        self.assertEqual(int(rec[z[field]]["mul"]), fastest)
                        self.assertAlmostEqual(float(z["mul_over_"+field]), int(z["mul"])/fastest)

    def test_revised_budget(self):
        path = report.BUDGET
        with (path / "unified.csv").open() as f:
            rows = list(csv.DictReader(f))
            self.assertEqual(len(rows), 1968)
            self.assertEqual(sum(int(r["m"])*int(r["n"]) for r in rows), 10704)
            f.seek(0)
            result = report.render(f, complete=True, budget=True)
        self.assertEqual(result, (path / "summary.csv").read_text())
        for folder, budget in ((path, True), (report.SELECT, False)):
            distribution = report.distribution((folder / "summary.csv").read_text(), budget)
            self.assertEqual(distribution, (folder / "distribution.csv").read_text())
        with (report.SELECT / "unified.csv").open() as f:
            fixed = {r["case"]: (r["inputs"], r["answers"]) for r in csv.DictReader(f)}
        known = {value[0] for value in fixed.values()}
        new = set()
        for r in rows:
            if r["suite"].startswith("test-"):
                self.assertNotIn(r["inputs"], known)
                new.add(r["inputs"])
            else:
                self.assertEqual(fixed[r["case"]], (r["inputs"], r["answers"]))
            if r["method"] in ("zero", "original"):
                self.assertEqual(r["work_B"], "0")
                self.assertEqual(r["work_read_B"], "0")
        self.assertEqual(len(new), 144)
