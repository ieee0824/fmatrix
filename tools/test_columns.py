import csv
import io
import json
import struct
import unittest

from armprobe import columns, column_report


class PublicCases(unittest.TestCase):
    def test_disjoint_rows_and_transpose(self):
        rows = [(0, 255, 127), (21, 40, 128), (50, 60, 70), (255, 240, 128)]
        for w, want in [(1, [0, -1, 0]), (2, [0, -2, -1]), (4, [0, -8, -4])]:
            a, x = columns.public_pair(rows, "mnist", w, 1, 3, 2)
            self.assertEqual(a, want)
            self.assertEqual(x, [-78, 127, -68, 112, -58, 0])
        with self.assertRaises(ValueError):
            columns.public_pair(rows, "mnist", 4, 3, 3, 2)
        a, x = columns.public_pair([(1, -1), (0, 0), (-1, 1)], "chess", 2, 1, 2, 2)
        self.assertEqual(a, [1, -1])
        self.assertEqual(x, [0, -1, 0, 1])

    def test_guest_payload(self):
        case = columns.Case(4, 3, 7, 4, "edges")
        data = case.encode(["U", "d"])
        self.assertEqual(struct.unpack_from("<6I", data), (len(data), 3, 7, 4, 4, 2))
        self.assertEqual(struct.unpack_from("<4i", data, len(data)-48), (7168, -7112, 56, 0))

    def test_suite(self):
        cases = columns.suites("public")
        self.assertEqual(len({c.name for c in cases}), 18)
        for c in cases:
            self.assertLessEqual(len(c.methods(None)), 32)
            self.assertEqual("V" in c.methods(None), c.n == 1)

    def test_fixed_sparsity(self):
        for w in (1, 2, 4):
            for div in (2, 8, 32):
                a, x = columns.Case(w, 5, 1024, 4, f"scatter{div}").operands()
                b, y = columns.Case(w, 5, 1024, 4, f"cluster{div}").operands()
                self.assertEqual(x, y)
                for h in range(0, len(a), 1024):
                    self.assertEqual(sorted(a[h:h+1024]), sorted(b[h:h+1024]))
                    self.assertEqual(sum(v != 0 for v in b[h:h+1024]), 1024//div)
                for i in range(0, len(b), 8):
                    self.assertIn(b[i:i+8].count(0), (0, 8))

    def test_full_summary(self):
        text = column_report.render(column_report.DEFAULT)
        self.assertEqual(text, (column_report.DEFAULT / "summary.csv").read_text())
        rows = list(csv.DictReader(io.StringIO(text)))
        self.assertEqual(len(rows), 7303)
        self.assertEqual(len({r["case"] for r in rows}), 279)
        self.assertEqual(sum(int(r["m"])*int(r["n"]) for r in rows), 18746529)

    def test_masks(self):
        folder = column_report.MASKS
        text = column_report.render(folder)
        self.assertEqual(text, (folder / "summary.csv").read_text())
        rows = list(csv.DictReader(io.StringIO(text)))
        self.assertEqual(len(rows), 1684)
        self.assertEqual(len({r["case"] for r in rows}), 120)
        self.assertEqual(sum(int(r["m"])*int(r["n"]) for r in rows), 2464191)


class ColumnReport(unittest.TestCase):
    def setUp(self):
        with (column_report.DEFAULT / "counts.csv").open() as f:
            self.raw = [r for r in csv.DictReader(f) if r["case"] == "outlier-w4-2048x256x4"]

    def data(self, rows):
        f = io.StringIO()
        writer = csv.DictWriter(f, list(rows[0]))
        writer.writeheader()
        writer.writerows(rows)
        f.seek(0)
        return {r["method"]: r for r in column_report.summarize(f)}

    def test_phases(self):
        results = self.data(self.raw)
        r = results["except4"]
        self.assertEqual(r["exceptions"], 8)
        self.assertEqual(r["first_insns"], r["left_insns"]+r["fresh_insns"])
        self.assertEqual(r["reuse_vs_byte"], 7)
        self.assertEqual(r["min_fresh"], 1)
        self.assertEqual(results["unrolled-pairs"]["min_first"], 1)

    def test_strict_threshold(self):
        control = dict(left_insns=10, fresh_insns=5)
        for left, fresh, count in [(16, 3, 4), (15, 3, 3), (9, 5, 1), (10, 5, 0), (1, 6, 0)]:
            self.assertEqual(column_report.strict_reuse(dict(left_insns=left, fresh_insns=fresh),
                                                        control), count)

    def test_reject_broken_counts(self):
        for key in ("together", "exceptions", "split", "tables", "insns", "work_B", "retained_B",
                    "arena_B", "dst_write_B", "n", "method", "phase"):
            with self.subTest(key=key):
                rows = [dict(r) for r in self.raw]
                for r in rows:
                    if r["method"] == "except4" and (r["phase"] == "fresh" or
                                                     key in ("work_B", "retained_B", *column_report.STATS)):
                        r[key] = "0" if key in ("insns", "dst_write_B") else "999"
                with self.assertRaises(ValueError):
                    self.data(rows)
        for rows in (self.raw[:-1], self.raw+self.raw[:1]):
            with self.assertRaises(ValueError):
                self.data(rows)

    def test_historical_shapes(self):
        for name, job in json.loads((column_report.DEFAULT / "runs.json").read_text()).items():
            if not job["use"]:
                with (column_report.DEFAULT / name).open() as f:
                    self.assertEqual(len(list(column_report.summarize(f))), sum(job["products"].values()))

    def test_mask_metadata(self):
        with (column_report.MASKS / "unified.csv").open() as f:
            raw = [r for r in csv.DictReader(f) if r["case"] == "chess-w2-2048x36x1"]
        data = self.data(raw)
        self.assertLessEqual(data["basis4"]["terms"], data["distinct4"]["terms"])
        self.assertEqual(data["basis4"]["terms"], 29564)
        for key in ("terms", "cuts", "retained_B", "work_B", "arena_B"):
            with self.subTest(field=key):
                bad = [dict(r) for r in raw]
                for r in bad:
                    if r["method"] == "basis4":
                        r[key] = "0"
                self.assertRaises(ValueError, self.data, bad)


if __name__ == "__main__":
    unittest.main()
