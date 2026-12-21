"""Host-only checks, no firmware or USB port required."""
from datetime import datetime, timedelta
import unittest

from large_profile import COLUMNS, PILOT, summary
from layout_check import layout
from large_order import ratios


class ProfileAudit(unittest.TestCase):
    def test_common_position_effect(self):
        def sample(order, us):
            return dict(order=order, encode_us=us//3, multiply_us=us-us//3,
                        cycle_ticks=us*700, cycles_per_tick=1, overflow=0)
        pair = [(sample(0, 800), sample(4, 100)), (sample(4, 200), sample(0, 400))]
        measured = ratios(3*pair)
        self.assertEqual(measured[:5], (3, "4.250000", "8.000000", "0.500000", "2.000000"))
        with self.assertRaises(ValueError):
            ratios([pair[0]]*6)

    def setUp(self):
        self.rows = []
        time = datetime(2026, 1, 1)
        for n in (32, 256, 1024):
            for i in range(2):
                for j, name in enumerate(PILOT if i == 0 else reversed(PILOT)):
                    time += timedelta(seconds=1)
                    d = 64 if n == 1024 else 1
                    us = {"packed": 6400, "vector4": 3200, "row16": 1600}[name]
                    enc = 100 if name == "row16" else 0
                    size, parts = layout(n, name) if name == "row16" else (4*n*n, 65 if n == 1024 else 1)
                    self.rows.append(dict(utc=time.isoformat(), n=n, method=name, round=i, order=j,
                                          vocab="8", span="64", seed="271", version="24",
                                          midr="410fb767", cache_type="1d152152", checksum="abcdef12",
                                          multiply_us=us-enc, encode_us=enc, left_bytes=size,
                                          cycles_per_tick=d, pmu_segments=parts,
                                          cycle_ticks=700*us//d, overflow=0,
                                          l1d_access=600, l1d_miss=30))

    def check(self):
        return [dict(zip(COLUMNS, r)) for r in summary(self.rows, pilot=True)]

    def test_baseline(self):
        last = self.check()[-1]
        self.assertEqual(last["base"], "vector4")
        self.assertEqual(last["paired_cycle_ratio"], "2.0000")
        self.assertEqual(last["matched_clock_ratio"], "2.0000")
        self.assertEqual(last["l1d_miss_percent"], "5.0000")

    def test_overflow(self):
        self.rows[0]["overflow"] = 0x100
        self.rows[5]["overflow"] = 0x400
        rec = self.check()[0]
        self.assertEqual((rec["access_samples"], rec["miss_samples"], rec["cycle_pairs"]),
                         (1, 2, 1))
        self.assertEqual(rec["paired_ratio"], "0.5000")

    def test_clock(self):
        self.rows[0]["cycle_ticks"] //= 2
        rec = self.check()[0]
        self.assertEqual(rec["matched_clock_pairs"], 1)
        self.assertEqual(rec["cycle_pairs"], 2)
        self.assertEqual(rec["paired_ratio"], "0.5000")

    def test_reject(self):
        for key, bad in (("cycles_per_tick", 1), ("checksum", "bad"), ("pmu_segments", 3),
                         ("midr", "410fb764"), ("overflow", 2), ("l1d_miss", 601)):
            with self.subTest(key=key):
                old = self.rows[-1][key]
                self.rows[-1][key] = bad
                with self.assertRaises(ValueError):
                    self.check()
                self.rows[-1][key] = old

    def test_wire_size(self):
        row16 = self.check()[2]
        self.assertEqual(row16["input_and_output_bytes"], 1096+2*4*32*32)
        self.rows[2]["left_bytes"] += 4
        with self.assertRaisesRegex(ValueError, "dictionary size"):
            self.check()

    def test_order(self):
        a, b = self.rows[3:5]
        for key in ("method", "encode_us", "left_bytes", "pmu_segments"):
            a[key], b[key] = b[key], a[key]
        with self.assertRaisesRegex(ValueError, "not reversed"):
            self.check()


if __name__ == "__main__":
    unittest.main()
