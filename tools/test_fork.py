import csv
import io
import unittest

from armprobe import fork_report as fr


class ForkTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        with (fr.DEFAULT/"unified.csv").open() as stream:
            cls.summary = fr.render(stream, complete=True)
            stream.seek(0)
            raw = list(csv.DictReader(stream))
        cls.raw = [r for r in raw if r["case"] == "tail-08"]
        cls.results = [r for r in raw if r["phase"] == "mul"]
        cls.rows = list(csv.DictReader(io.StringIO(cls.summary)))

    def test_complete(self):
        self.assertEqual(self.summary, (fr.DEFAULT/"summary.csv").read_text())
        self.assertEqual(len(self.results), 1240)
        self.assertEqual(sum(int(r["m"]) for r in self.results), 439600)
        self.assertEqual(len(self.rows), 372)
        for prefix, bad_sum, bad_all in (("count-", 34, 29), ("charge-", 0, 2)):
            q = [r for r in self.rows if r["layout"].startswith(prefix)]
            self.assertEqual(sum(int(r["saved_mul"]) < 0 for r in q), bad_sum)
            self.assertEqual(sum(int(r["saved_fresh"]) < 0 for r in q), bad_all)

    def test_tail(self):
        group = {r["layout"]: r for r in self.rows if r["case"] == "tail-08"}
        a, b = group["count-adjacent"], group["charge-adjacent"]
        self.assertEqual((int(a["saved"]), int(a["saved_mul"])), (128, -1792))
        self.assertEqual((int(b["saved"]), int(b["saved_mul"])), (0, 0))

    def test_slot_identity(self):
        fc = fr.fc
        p = next(fc.problems("fork_random"))
        choice = fc.oracle(fc.sc.support(p), fc.CODES[2])
        self.assertEqual((choice.slot, choice.repeated), (3, 4))
        for r in self.rows:
            if r["case"] == p.name and r["layout"] == "count-refine":
                self.assertEqual((int(r["replace_slot"]), int(r["repeated"])), (3, 4))

    def test_tamper(self):
        def verify(rows):
            f = io.StringIO()
            w = csv.DictWriter(f, list(rows[0]))
            w.writeheader()
            w.writerows(rows)
            f.seek(0)
            fr.render(f)
        verify(self.raw)
        self.assertRaises(ValueError, verify, self.raw[:-1])
        self.assertRaises(ValueError, verify, self.raw+self.raw[:1])
        for field in ("insns", "records", "active", "work_read_B", "retained_B",
                      "replace_slot", "repeated", "inputs", "answer", "leftovers"):
            with self.subTest(field=field):
                rows = [r.copy() for r in self.raw]
                next(r for r in rows if r["layout"] == "count-small" and r["phase"] == "mul")[field] += "1"
                self.assertRaises(ValueError, verify, rows)
