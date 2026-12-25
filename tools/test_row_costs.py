"""Regression and independent gap checks for group-specific pricing."""
import unittest

import row_costs as rp
import share_certificate as sc


class RowCosts(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.data = rp.archive()
        cls.summary = list(rp.bounds(cls.data, sc.archive()))

    def test_reach(self):
        # Row zero can match 0,1 or 1,2 but cannot use both.
        data = [1, 1, 1, -1, -1, 0, 0, 2, 2]
        self.assertEqual(list(rp.accounting(data, 3, 3)),
                         [(3, 3, 2, False), (2, 2, 2, False), (2, 2, 2, False)])
        for width in (256, 257):
            pair = [1]+[0]*(width-2)+[1]
            c = 2 if width == 256 else 0
            self.assertEqual(list(rp.accounting(pair*2, 2, width)), [(2, c, c, True)]*2)
        self.assertEqual(list(rp.accounting([0]*4, 2, 2)), [(0, 0, 0, False)]*2)

    def test_results(self):
        rows = self.summary
        self.assertEqual(len(rows), 60)
        self.assertEqual(sum(x["gap"] == 0 for x in rows), 16)
        self.assertEqual(sum(x["cert_steps"] > x["best_steps"] for x in rows), 16)
        self.assertEqual(sum(x["old_steps"] > x["new_steps"] for x in rows), 19)
        self.assertEqual(sum(x["old_steps"] == x["new_steps"] for x in rows), 41)
        self.assertEqual(sum(x["old_B"] < x["new_B"] for x in rows), 17)

    def test_bad_plan(self):
        r = self.data["bcsstk14-binary"]
        for k, v in (("covered", -1), ("matched", 10**6), ("items", 0), ("row-pair_terms", 0),
                     ("row-whole_steps", 0), ("row-pair_lower", 10**6), ("row-chord_score", 0)):
            with self.subTest(k=k), self.assertRaises(ValueError):
                rp.check(r | {k: v})


if __name__ == "__main__":
    unittest.main()
