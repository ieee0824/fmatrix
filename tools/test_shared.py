import csv
import io
import unittest

from armprobe import shared_cases as sc, band_report as report


class SharedTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        with (report.SHARED / "unified.csv").open() as stream:
            cls.buf = report.render(stream, complete=True, shared=True)
            stream.seek(0)
            cls.raw = [r for r in csv.DictReader(stream) if r["case"] == "nested-0008-shuffle"]
        cls.rows = list(csv.DictReader(io.StringIO(cls.buf)))

    def test_complete(self):
        self.assertEqual((report.SHARED / "summary.csv").read_text(), self.buf)
        self.assertEqual(len(self.rows), 939)
        self.assertEqual(sum(int(r["m"]) for r in self.rows), 184169)
        self.assertEqual(len({r["case"] for r in self.rows}), 69)
        data = [r for r in self.rows if r["layout"] == "shared-refine"]
        self.assertEqual(sum(r["row_bound"] == r["records"] for r in data), 40)
        self.assertEqual(sum(int(r["reuse_vs_armcsr"]) > 0 for r in data), 52)

    def test_pair_sets(self):
        for p in [sc.synthetic("duplicates", 2, 20, 256), sc.synthetic("nested", 4, 20, 256),
                  sc.synthetic("random", 21, 20, 256)]:
            rows = sc.support(p)
            for order in sc.ORDERS:
                pairs = sc.pairing(rows, order)
                self.assertEqual({j for pair in pairs for j in pair if j != -1}, set().union(*rows))
                cost = sum(a in row or b in row for row in rows for a, b in pairs)
                counts = sc.reference(rows, order)
                self.assertEqual(cost, counts.records)
                if order == "refine":
                    self.assertEqual(counts, sc.reference(sc.support(sc.permuted(p)), order))

    def test_permutation(self):
        by_name = {r["case"]: r for r in self.rows if r["layout"] == "shared-refine"}
        remapped = 0
        for name, r in by_name.items():
            if name.endswith("-shuffle"):
                remapped += 1
                a = by_name[name.removesuffix("-shuffle")]
                self.assertNotEqual(a["inputs"], r["inputs"])
                for key in ("answer", "records", "retained_B", "work_B", "fresh_insns"):
                    self.assertEqual(a[key], r[key], (name, key))
        self.assertEqual(remapped, 15)

    def test_mutations(self):
        def verify(rows):
            stream = io.StringIO()
            w = csv.DictWriter(stream, list(rows[0]))
            w.writeheader()
            w.writerows(rows)
            stream.seek(0)
            report.render(stream, shared=True)
        verify(self.raw)
        self.assertRaises(ValueError, verify, self.raw[1:])
        self.assertRaises(ValueError, verify, self.raw+self.raw[:1])
        for field in sc.EXTRA + report.PAIR + ["work_B", "retained_B", "work_read_B", "bcc",
                                                "insns", "inputs", "arena_B", "answer", "layout"]:
            with self.subTest(field=field):
                records = [r.copy() for r in self.raw]
                row = next(r for r in records if r["layout"] == "shared-refine" and r["phase"] == "mul")
                row[field] += "1"
                self.assertRaises(ValueError, verify, records)


class PreparationTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        from armprobe import shared_delta
        cls.delta = shared_delta
        cls.stages = [shared_delta.load(report.SHARED.parent/name) for name in shared_delta.BOUNDED]

    def test_replay(self):
        for i in (3, 4):
            stage = self.delta.BOUNDED[i-1]
            expected = (report.SHARED.parent/stage/"preparation.csv").read_text()
            out = self.delta.compare(self.stages[:i])
            self.assertEqual(expected, out)
            self.assertEqual(len(list(csv.DictReader(io.StringIO(out)))), 207)

    def test_unchanged(self):
        for method, phase, field in (("armcsr", "left", "insns"), ("shared-refine", "mul", "bcc"),
                                     ("shared-small", "left", "records"), ("shared-refine", "right", "loads"),
                                     ("shared-adjacent", "left", "arena_B")):
            with self.subTest(method=method, phase=phase, field=field):
                stages = list(self.stages)
                last = stages[-1].copy()
                key = ("edges", "limit-131071", method, phase)
                last[key] = dict(last[key])
                last[key][field] += 1
                stages[-1] = last
                self.assertRaises(ValueError, self.delta.compare, stages)
