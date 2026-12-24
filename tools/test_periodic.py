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
