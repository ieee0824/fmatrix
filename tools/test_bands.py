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


class ARMCSRTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        with (report.ARMCSR / "unified.csv").open() as source:
            cls.buf = report.render(source, complete=True, csr=True)
            source.seek(0)
            cls.raw = [r for r in csv.DictReader(source) if r["case"] == "csr-065537"]
        cls.rows = list(csv.DictReader(io.StringIO(cls.buf)))

    def test_complete(self):
        self.assertEqual((report.ARMCSR / "summary.csv").read_text(), self.buf)
        self.assertEqual(len(self.rows), 1098)
        self.assertEqual(sum(int(r["m"]) for r in self.rows), 224613)
        self.assertEqual(len({r["case"] for r in self.rows}), 65)

    def test_edges(self):
        for p in inputs.problems("csr_edges"):
            counts = []
            for i in range(p.m):
                row = p.left[i*p.k:(i+1)*p.k]
                for j in range(0, len(row), 65536):
                    counts.append(sum(v != 0 for v in row[j:j+65536]))
            r = next(r for r in self.rows if r["case"] == p.name and r["layout"] == "armcsr")
            self.assertEqual(int(r["tail_items"]), sum(v % 8 for v in counts))
            self.assertEqual(int(r["octets"]), sum(v//8 for v in counts))
            self.assertEqual(int(r["retained_B"]), 4*(len(counts)+sum(counts)))

    def test_tamper(self):
        for field in inputs.CSR_META + ["bcc", "insns", "retained_B", "work_read_B"]:
            with self.subTest(field=field):
                records = [r.copy() for r in self.raw]
                for row in records:
                    if field in inputs.CSR_META or row["layout"] == "armcsr" and row["phase"] == "mul":
                        row[field] = str(1+int(row[field]))
                stream = io.StringIO()
                w = csv.DictWriter(stream, list(records[0]))
                w.writeheader()
                w.writerows(records)
                stream.seek(0)
                self.assertRaises(ValueError, report.render, stream, csr=True)


class NearTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        with (report.NEAR / "unified.csv").open() as src:
            cls.buf = report.render(src, complete=True, near=True)
            src.seek(0)
            cls.raw = [r for r in csv.DictReader(src) if r["case"] == "mnist-4"]
        cls.rows = list(csv.DictReader(io.StringIO(cls.buf)))

    def test_complete(self):
        self.assertEqual((report.NEAR / "summary.csv").read_text(), self.buf)
        self.assertEqual(len(self.rows), 789)
        self.assertEqual(sum(int(r["m"]) for r in self.rows), 170948)
        self.assertEqual(len({(r["suite"], r["case"]) for r in self.rows}), 72)

    def test_distance(self):
        rows = [r for r in self.rows if r["suite"] == "distance" and r["layout"].startswith("near")]
        self.assertEqual(len({r["answer"] for r in rows}), 1)
        self.assertEqual(len({r["inputs"] for r in rows}), 8)
        for r in rows:
            d = int(r["case"].split("-")[-1])
            n, radius = int(r["nnz"]), int(r["radius"])
            self.assertEqual(int(r["records"]), n//2 if d <= radius else n)
            self.assertEqual(int(r["work_B"]), 4*2048*radius)
        for r in inputs.RADII:
            for d in (1, 3, 8, 16):
                p = inputs.distance(2, d)
                self.assertEqual(inputs.matching(p, r).records, 128 if d <= r else 256)

    def test_mutations(self):
        for field in report.PAIR + ["work_B", "retained_B", "work_read_B", "insns", "bcc"]:
            with self.subTest(field=field):
                records = [r.copy() for r in self.raw]
                for row in records:
                    if row["layout"] == "near-1" and (field in report.PAIR or row["phase"] == "mul"):
                        row[field] = str(1+int(row[field]))
                stream = io.StringIO()
                writer = csv.DictWriter(stream, list(records[0]))
                writer.writeheader()
                writer.writerows(records)
                stream.seek(0)
                self.assertRaises(ValueError, report.render, stream, near=True)

    def test_word_scan_does_not_change_product(self):
        directory = report.NEAR.parent / "near-words"
        with (directory / "unified.csv").open() as src:
            out = report.render(src, complete=True, near=True)
        self.assertEqual((directory / "summary.csv").read_text(), out)
        rows = list(csv.DictReader(io.StringIO(out)))
        changed = 0
        for old, new in zip(self.rows, rows, strict=True):
            for k in ("suite", "case", "layout", "inputs", "answer", "records", "retained_B",
                      "right_insns", "mul_insns", "fresh_insns", "work_B", "bcc", "taken",
                      "model_mispredict", "flips", "access_B"):
                self.assertEqual(old[k], new[k])
            if old["radius"] != "0" and int(new["left_insns"]) < int(old["left_insns"]):
                changed += 1
        self.assertEqual(changed, 251)
