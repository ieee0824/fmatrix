"""Keep strict ARM instruction and cache boundaries exact, including ties."""
from fractions import Fraction
import unittest

import row_control_costs as costs


class ControlCosts(unittest.TestCase):
    def test_strict_comparison(self):
        for saved in range(-5, 6):
            for twice_extra in range(-10, 11):
                extra = Fraction(twice_extra, 2)
                test = costs.interval(saved, extra)
                boundary = Fraction(saved, extra) if extra else 0
                for value in (0, Fraction(1, 3), 2, 100, max(0, boundary), max(0, boundary+1)):
                    if test in ("all", "none"):
                        predicted = test == "all"
                    elif test[0] == "<":
                        predicted = value < Fraction(test[1:])
                    else:
                        self.assertEqual(test[0], ">")
                        predicted = value > Fraction(test[1:])
                    self.assertEqual(predicted, saved > value*extra)

    def test_setup_boundary(self):
        self.assertEqual(costs.reuse(12, 4), 4)
        self.assertEqual(costs.reuse(11, 4), 3)
        self.assertEqual(costs.reuse(0, 1), 1)
        self.assertEqual(costs.reuse(32, 0), "never")
        self.assertEqual(costs.reuse(32, -1), "never")

    def test_all_minima(self):
        self.assertEqual(costs.names(dict(a=9, b=8, c=8, d=10)), "b c")
