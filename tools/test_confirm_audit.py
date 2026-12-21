"""Test pairings and payload checks with artificial metadata, no device."""
import unittest

from confirm_audit import RAW, CODED, COMPARISONS, check


class Confirm(unittest.TestCase):
    def setUp(self):
        self.rows = []
        for r in range(-1, 6):
            methods = list(RAW+CODED)
            if r%2:
                methods.reverse()
            for j, name in enumerate(methods):
                size = (8 if name in RAW else 6)*512*512
                us = 1600 if name == "packed" else 800
                self.rows.append(dict(kind="spread", m=512, k=512, n=512, round=r, order=j,
                                      method=name, version=25, max_error=0, device_us=us,
                                      cycles=us*700, reps=1, l1d_access=800, l1d_miss=30,
                                      overflow=0, midr="410fb767", cache_type="1d152152",
                                      crc="same", request_bytes=24+size, left_bytes=size//2))

    def test_pairs(self):
        ratios = list(check("spread", self.rows))
        self.assertEqual(len(ratios), len(COMPARISONS))
        self.assertEqual(ratios[0][8:12], ("2.000000",)*4)

    def test_rejection(self):
        for key, value in (("crc", "bad"), ("order", 9), ("n", 9),
                           ("cycles", 44000), ("l1d_miss", 8000), ("max_error", ".01")):
            with self.subTest(key=key), self.assertRaises(ValueError):
                list(check("spread", self.rows[:-1]+[dict(self.rows[-1], **{key:value})]))
        with self.assertRaises(ValueError):
            list(check("spread", self.rows[:-1]))
