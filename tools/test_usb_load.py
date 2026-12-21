"""Reject missing or unstable host signals for the sensitivity analysis."""
import unittest

from usb_report import similar_load


def pair(lo, hi):
    return dict(load1_before=lo, load1_after=hi)


class USBLoad(unittest.TestCase):
    def test_window(self):
        self.assertTrue(similar_load(pair(7.2, 7), pair(8, 7.7)))
        self.assertFalse(similar_load(pair(7.2, 7), pair(8.1, 7.7)))
        self.assertFalse(similar_load(pair(8.1, 8.8), pair(8.3, 8.1)))
        self.assertFalse(similar_load(pair(1, 3), pair(3, 1)))

    def test_invalid(self):
        for x in [float("inf"), float("nan"), -1]:
            with self.subTest(x=x), self.assertRaises(ValueError):
                similar_load(pair(2, 3), pair(x, 2))


if __name__ == "__main__":
    unittest.main()
