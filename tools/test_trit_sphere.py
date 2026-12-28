"""Independent edge checks for the four-position mod-three certificate."""
import unittest
from fractions import Fraction as Q
from itertools import product

from trit_sphere import ball_beats, canonical, variance_reduction, verify


class SphereTest(unittest.TestCase):
    def test_orbits(self):
        counts = {}
        for v in product((1,3,5,7), repeat=3):
            k = canonical(v)
            counts[k] = counts.get(k,0)+1
            self.assertEqual(variance_reduction(v,4),variance_reduction(k,4))
        self.assertEqual(counts,{(1,1,1):16,(1,1,3):48})

    def test_bounds(self):
        savings, old, upper, lower = verify()
        self.assertEqual(savings,{(1,1,1): Q(1251,8192),(1,1,3): Q(5855,32768)})
        self.assertLess(upper,lower)
        self.assertLess(lower,old)
        self.assertFalse(ball_beats(upper,2*243**2))
        self.assertTrue(ball_beats(upper,3*243**2))


if __name__ == "__main__":
    unittest.main()
