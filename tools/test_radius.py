import csv
import io
from pathlib import Path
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

    def check_near(self, suite, inputs):
        with (band_report.NEAR / "summary.csv").open() as f:
            near = [r for r in csv.DictReader(f) if r["suite"] == suite and r["radius"] != "0"]
        names = set()
        for meta, counts in inputs:
            names.add(meta["case"])
            for limit in band_cases.RADII:
                row = next(r for r in near if r["case"] == meta["case"] and int(r["radius"]) == limit)
                self.assertEqual(counts[3*limit:3*limit+3], tuple(int(row[z]) for z in
                                 ("records", "full_eights", "leftovers")))
                self.assertEqual(meta["occupied"], int(row["occupied_pieces"]))
                self.assertEqual(meta["nnz"], int(row["nnz"]))
        self.assertEqual(names, {r["case"] for r in near})

    def test_profiles_match_generated_products(self):
        def profiles():
            for p in band_cases.problems("distance"):
                data = bytes(v & 255 for v in p.left)
                occupied, counts = radius.oracle(p.m, p.k, data, p.k, max(band_cases.RADII))
                yield dict(case=p.name, occupied=occupied, nnz=len(data)-data.count(0)), counts
        self.check_near("distance", profiles())

    def test_profiles_match_public_products(self):
        root = Path(__file__).resolve().parents[1] / "build"
        if not all((root / f).is_file() for f in ("t10k-images-idx3-ubyte.gz", "kr-vs-kp.data")):
            self.skipTest("optional public inputs: tools/mnist.sh and tools/chess.sh")
        _, profiles = radius.series("images")
        self.check_near("images", profiles)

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
