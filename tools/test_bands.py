import csv
import io
import unittest

from armprobe import band_cases as inputs, band_report as report


class BandTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        with (report.DEFAULT / "unified.csv").open() as source:
            cls.buf = report.render(source, complete=True)
            source.seek(0)
            cls.raw = [r for r in csv.DictReader(source) if r["case"] == "group-016-swap-000"]
        cls.rows = list(csv.DictReader(io.StringIO(cls.buf)))

    def test_complete(self):
        self.assertEqual((report.DEFAULT / "summary.csv").read_text(), self.buf)
        self.assertEqual(len(self.rows), 745)
        self.assertEqual(len({r["case"] for r in self.rows}), 47)
        self.assertEqual(sum(int(r["m"]) for r in self.rows), 191967)
        self.assertEqual(sum(r["layout"].startswith("band") and r["zeros"] == "0"
                             for r in self.rows), 435)

    def test_geometry(self):
        case = inputs.locally_shared(16)
        expected = inputs.Geometry(12, 48, 768, 4, 0, 0)
        for narrow in (True, False):
            self.assertEqual(inputs.reference(inputs.occupancy(case), "optimal", narrow), expected)
        for r in self.raw:
            if r["layout"].endswith("optimal"):
                self.assertEqual(tuple(int(r[k]) for k in report.GEOM),
                                 tuple(expected.__dict__.values()))
        for suite in ("tails", "permutation"):
            for p in inputs.problems(suite):
                rows = inputs.occupancy(p)
                for rec in self.rows:
                    if rec["case"] == p.name and rec["layout"].startswith("band"):
                        mode = rec["layout"].split("-")[1]
                        g = inputs.reference(rows, mode, rec["layout"].startswith("band4"))
                        self.assertTrue(all(int(rec[k]) == v for k, v in g.__dict__.items()))

    def test_mutations(self):
        def verify(rows):
            stream = io.StringIO()
            w = csv.DictWriter(stream, list(rows[0]))
            w.writeheader()
            w.writerows(rows)
            stream.seek(0)
            report.render(stream)
        verify(self.raw)
        self.assertRaises(ValueError, verify, self.raw[1:])
        self.assertRaises(ValueError, verify, self.raw+self.raw[:1])
        for field in report.GEOM + ["retained_B", "work_B", "work_read_B", "insns",
                                    "inputs", "arena_B", "answer", "layout"]:
            with self.subTest(field=field):
                records = [r.copy() for r in self.raw]
                row = next(r for r in records if r["layout"] == "band8-optimal" and r["phase"] == "mul")
                row[field] = row[field]+"1"
                self.assertRaises(ValueError, verify, records)
