"""Offline tests for selection of the independently calibrated dense control."""
import csv
from pathlib import Path
from tempfile import TemporaryDirectory
import unittest

from controls import sweep_methods
from pick_strip import select, NAMES, SIZES


class PickStripTest(unittest.TestCase):
    def setUp(self):
        self.rows = []
        for n in SIZES:
            for j in range(6):
                for i, name in enumerate(NAMES if j%2 == 0 else reversed(NAMES)):
                    us = {("vector4", 512): 250, ("vector4", 768): 4000,
                          ("vector4-w16", 512): 900, ("vector4-w16", 768): 800}.get((name, n), 1000)
                    self.rows.append(dict(n=n, m=n, k=n, method=name, order=i, round=j,
                                          kind="random", version=25, crc="00112233",
                                          left_bytes=4*n*n, request_bytes=8*n*n+24, max_error=0,
                                          midr="410fb767", cache_type="1d152152", overflow=0,
                                          reps=1, device_us=us, cycles=700*us))

    def test_relative(self):
        best = select(self.rows)[0]
        self.assertEqual(best[0], "vector4-w16")
        self.assertAlmostEqual(best[3], (1/.72)**.5)
        self.assertAlmostEqual(best[3], best[4])

    def test_full_sweep(self):
        with self.assertRaisesRegex(ValueError, "calibration"):
            sweep_methods(25)
        with TemporaryDirectory() as root:
            p = Path(root) / "strips.csv"
            with p.open("w") as f:
                out = csv.DictWriter(f, self.rows[0].keys())
                out.writeheader()
                out.writerows(self.rows)
            self.assertEqual(sweep_methods(25, p),
                             ("stripe", "packed", "literal-fused", "fused",
                              "literal-row16", "row16", "vector4-w16"))

    def test_errors(self):
        for key, value in (("crc", "bad"), ("order", 9), ("version", 24),
                           ("max_error", float("nan")), ("cycles", 40000), ("reps", 2)):
            with self.subTest(key=key), self.assertRaises(ValueError):
                select(self.rows[:-1]+[dict(self.rows[-1], **{key:value})])
        with self.assertRaises(ValueError):
            select(self.rows[:-1])
        with self.assertRaises(ValueError):
            select(self.rows+self.rows[:1])


if __name__ == "__main__":
    unittest.main()
