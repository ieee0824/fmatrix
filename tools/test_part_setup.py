import math
import unittest

from part_setup import crossing


class ReuseTest(unittest.TestCase):
    def test_strict(self):
        self.assertEqual(crossing(16, 1, 4, 3), 7)
        self.assertEqual(crossing(17, 1, 4, 3), 7)
        self.assertEqual(crossing(1, 1, 4, 3), 1)
        self.assertEqual(crossing(20, 2, 0, 2), math.inf)
        self.assertEqual(crossing(2, 2, 2, 2), math.inf)
        self.assertEqual(crossing(1, 2, 2, 2), 1)
        self.assertEqual(crossing(1, 4, 2, 3), math.inf)

    def test_enumeration(self):
        for a in range(9):
            for b in range(9):
                for p in range(1, 7):
                    for q in range(1, 7):
                        # All finite crossings for this grid occur by the ninth use.
                        good = [a+i*p < b+i*q for i in range(1, 17)]
                        first = next((i+1 for i in range(16) if all(good[i:])), math.inf)
                        self.assertEqual(first, crossing(a, p, b, q))


if __name__ == "__main__":
    unittest.main()
