import math
import unittest
from residual_report import crossover


class CrossoverTest(unittest.TestCase):
    def test_strict(self):
        self.assertEqual(crossover(0., 1., 2.), 1)
        self.assertEqual(crossover(2., 1., 2.), 3)
        self.assertEqual(crossover(3., 2., 4.), 2)
        self.assertEqual(crossover(0., 1., 1.), math.inf)
        self.assertEqual(crossover(0., 2., 1.), math.inf)


if __name__ == "__main__":
    unittest.main()
