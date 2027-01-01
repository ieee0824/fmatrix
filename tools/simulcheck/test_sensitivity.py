"""Checks for the across-order diagnostic, independent of host speed."""
import unittest

from sensitivity import extremes


def measurements(multiplier, time1, time2):
    return {clock + suffix: multiplier * unit * elapsed
            for clock, unit in (("wall", 1), ("cpu", 3), ("thread", 7))
            for suffix, elapsed in (("1", time1), ("2", time2))}


class Sensitivity(unittest.TestCase):
    def test_slow_second_order(self):
        # Perfect factor of two in both orders with threefold host drift.
        a, b = measurements(1, 10, 30), measurements(2, 10, 30)
        self.assertEqual(extremes(a, b), (2 / 3, 6))
        self.assertEqual(extremes(b, a), (1 / 6, 1.5))

    def test_different_clock_units(self):
        a, b = measurements(1, 10, 10), measurements(2, 10, 10)
        self.assertEqual(extremes(a, b), (2, 2))
        a["cpu2"] *= 2
        self.assertEqual(extremes(a, b), (1, 2))


if __name__ == "__main__":
    unittest.main()
