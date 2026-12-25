"""Check whole-number cutovers independently of the existing interval routine."""
from itertools import product
import unittest

import product_intervals as pi


class Intervals(unittest.TestCase):
    def test_ties_and_unbounded_counts(self):
        limit = 2**61+37
        self.assertEqual(pi.segments({"a": (1, 4), "b": (1+limit, 3)}),
                         [(1, limit-1, "a"), (limit, 0, "b")])
        # A permanent tie resolves alphabetically, not by insertion order.
        self.assertEqual(pi.segments({"z": (1, 3), "a": (1, 3), "b": (8, 3)}), [(1, 0, "a")])
        self.assertEqual(pi.AT, (1, 2, 10, 100, 500, 1000, 0))

    def test_small_recipes(self):
        # The last positive crossing is at most 3 for costs in 1..4.
        for a, b, c in product(list(product(range(1, 5), repeat=2)), repeat=3):
            recipes = {"m": a, "u": b, "v": c}
            cuts = pi.segments(recipes)
            for n in range(1, 6):
                _, _, expected = min((x+n*y, y, k) for k, (x, y) in recipes.items())
                self.assertEqual([k for lo, hi, k in cuts if lo <= n and (not hi or hi >= n)],
                                 [expected])

    def test_allowed_controls_change_with_budget(self):
        rows = {"dense": (1, 1, 101), "csr": (1, 2, 100),
                "right-paired-8": (2, 1, 100), "small": (4, 1, 80)}
        options = pi.costs(rows, True)
        self.assertNotIn("dense", options)
        self.assertEqual(set(pi.controls(options, pi.BASE)), {"csr", "right-paired-8"})
        self.assertEqual(pi.best(options, 1), "right-paired-8")
        self.assertEqual(pi.best(pi.costs(rows, False), 1), "dense")


if __name__ == "__main__":
    unittest.main()
