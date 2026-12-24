import csv
import io
import unittest

from armprobe import large, large_report


class LargeStreamTests(unittest.TestCase):
    def test_dense_reference(self):
        for m, k, n in ((1, 1, 1), (4, 7, 3), (6, 2, 9), (5, 33, 4)):
            left, right = large.marks(m, k, n)
            dense = []
            for i in range(m):
                for j in range(n):
                    dense.append(sum(sum(v for t, v in left[:i+1] if t <= h) *
                                     sum(v for t, v in right[:j+1] if t <= h) for h in range(k)))
            self.assertEqual(large.integral(left, right, k, False), dense[-1] & large.MASK)
            self.assertEqual(large.integral(left, right, k, True), sum(dense) & large.MASK)

    def test_all_streams(self):
        folder = large_report.DEFAULT
        with (folder / "unified.csv").open() as stream:
            data = large_report.render(stream, complete=True)
        self.assertEqual(data, (folder / "summary.csv").read_text())
        rows = list(csv.DictReader(io.StringIO(data)))
        self.assertEqual(len(rows), 8)
        huge = {row["method"]: row for row in rows if row["case"] == "large"}
        self.assertEqual(int(huge["point"]["outputs"]), 1 << 32)
        self.assertEqual(int(huge["point"]["dense_out_B"]), 32 << 30)
        self.assertEqual(int(huge["visit48"]["dense_inputs_B"]), 64 << 40)
        self.assertEqual(int(huge["point"]["work_B"]), 8*65536)
        self.assertLess(int(huge["visit48"]["work_B"]), 540000)

    def test_reject_damaged_csv(self):
        with (large_report.DEFAULT / "unified.csv").open() as stream:
            rows = [r for r in csv.DictReader(stream) if r["case"] == "odd"]

        def render(records, complete=False):
            raw = io.StringIO()
            writer = csv.DictWriter(raw, list(rows[0]))
            writer.writeheader()
            writer.writerows(records)
            raw.seek(0)
            return large_report.render(raw, complete)

        self.assertRaises(ValueError, render, rows, True)
        self.assertRaises(ValueError, render, rows + rows[:1])
        self.assertRaises(ValueError, render, rows[:-1])
        for field in ("m", "k", "n", "last", "checksum", "outputs", "work_B", "retained_B",
                      "arena_B", "dst_read_B", "dst_write_B", "l1_dirty_end", "write_B", "insns"):
            with self.subTest(field=field):
                bad = [r.copy() for r in rows]
                r = next(r for r in bad if r["method"] == "visit48" and r["phase"] == "visit")
                r[field] = "0" if field in ("insns", "write_B") else "999"
                with self.assertRaises(ValueError):
                    render(bad)
