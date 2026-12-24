import csv
import io
import unittest

from armprobe import band_cases, band_report, radius, radius_report as report


class RadiusTests(unittest.TestCase):
    def test_complete(self):
        for folder, compact, profiles, triples in ((report.DEFAULT, False, 172, 6072),
                                                   (report.COMPACT, True, 312, 10026)):
            with (folder / "unified.csv").open() as f:
                rows = list(csv.DictReader(f))
                self.assertEqual(profiles, len(rows))
                self.assertEqual(triples, sum(1+int(r["max_radius"]) for r in rows))
                f.seek(0)
                buf = report.render(f, complete=True, compact=compact)
            self.assertEqual((folder / "summary.csv").read_text(), buf)

    def test_profiles_match_real_products(self):
        with (band_report.NEAR / "summary.csv").open() as f:
            near = [r for r in csv.DictReader(f) if r["suite"] == "images" and r["radius"] != "0"]
        _, profiles = radius.series("images")
        for meta, counts in profiles:
            for limit in band_cases.RADII:
                row = next(r for r in near if r["case"] == meta["case"] and int(r["radius"]) == limit)
                self.assertEqual(counts[3*limit:3*limit+3], tuple(int(row[z]) for z in
                                 ("records", "full_eights", "leftovers")))
                self.assertEqual(meta["occupied"], int(row["occupied_pieces"]))
                self.assertEqual(meta["nnz"], int(row["nnz"]))

    def test_width_independent_storage(self):
        with (report.COMPACT / "summary.csv").open() as f:
            scales = [r for r in csv.DictReader(f) if r["suite"] == "scales"]
        self.assertEqual({int(r["stack_B"]) for r in scales}, {1216})
        self.assertEqual(max(int(r["sweep_B"]) for r in scales), 2097952)

    def test_mutations(self):
        with (report.COMPACT / "unified.csv").open() as f:
            rows = [r for r in csv.DictReader(f) if r["case"] == "radii-016"]

        def check(records):
            f = io.StringIO()
            w = csv.DictWriter(f, list(rows[0]))
            w.writeheader()
            w.writerows(records)
            f.seek(0)
            report.render(f, compact=True)
        check(rows)
        self.assertRaises(ValueError, check, rows[:-1])
        self.assertRaises(ValueError, check, rows+rows[:1])
        for field in ("inputs", "counts", "segments", "occupied", "max_radius",
                      "input_B", "arena_B", "work_read_B", "layout", "taken"):
            with self.subTest(field=field):
                records = [r.copy() for r in rows]
                row = next(r for r in records if r["layout"] == "stack-dense")
                row[field] = "1000000000"
                self.assertRaises(ValueError, check, records)
