"""Compare predicted footprints against both recorded and small exact data."""
from pathlib import Path
import unittest

from controls import records
from layout_check import layout, primitive


class Layout(unittest.TestCase):
    def test_signed_dyadic(self):
        self.assertEqual(primitive((0, 2, -6)), primitive((0, -16, 48)))
        self.assertNotEqual(primitive((2, -6)), primitive((6, -18)))
        self.assertNotEqual(primitive((2, -6)), primitive((2, -4)))

    def test_historical(self):
        for label in ("size", "narrow", "wide", "xl"):
            for row in records(Path("results")/f"pi-v14-{label}.csv"):
                if row["method"] not in ("fused", "literal-fused"):
                    continue
                args = [int(row[k]) for k in ("vocab", "span", "seed")]
                expected, _ = layout(int(row["n"]), row["method"], *args)
                self.assertEqual(expected, int(row["left_bytes"]))

    def test_row16(self):
        for row in records(Path("results/pi-v24-check-pmu.csv")):
            if row["method"] == "row16":
                self.assertEqual(layout(int(row["n"]), row["method"]),
                                 (int(row["left_bytes"]), int(row["pmu_segments"])))
        self.assertEqual(layout(4096, "row16"), (655632, 65))


if __name__ == "__main__":
    unittest.main()
