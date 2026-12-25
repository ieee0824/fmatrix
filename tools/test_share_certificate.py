"""Mutations and boundary cases for the pair and price certificates."""
import unittest

import price_common as pc
import share_certificate as sc


class Certificates(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.refs = pc.archive()
        cls.rows = sc.archive()
        cls.report = list(sc.bounds(cls.rows, cls.refs))

    def test_pairs(self):
        self.assertEqual(list(sc.coverage([1, 0, 1, 1, 2, 0, 2, 1, 0, 0, 0, 0], 3, 4)),
                         [(3, 2), (2, 2), (1, 0), (0, 0)])
        self.assertEqual(list(sc.coverage([1, 0, 1, 1, 1, 1], 2, 3)), [(2, 0), (3, 0)])
        for k in (256, 257):
            row = [1]+[0]*(k-2)+[1]
            self.assertEqual(list(sc.coverage(row*2, 2, k)), [(2, 2 if k == 256 else 0)]*2)
        self.assertEqual(list(sc.coverage([1]*8, 2, 4)), [(4, 4)]*2)

    def test_bounds(self):
        self.assertEqual(len(self.report), 60)
        self.assertEqual([sum(x[k] == x["steps"] for x in self.report)
                          for k in ("previous", "pair", "lower")], [8, 9, 14])
        self.assertEqual(sum(r["saved"] > 0 for r in self.report), 9)
        self.assertEqual(sum(r["size_B"] > r["original_B"] for r in self.report), 8)
        best = max(self.report, key=lambda r: r["original"]/r["steps"])
        self.assertEqual((best["case"], best["original"], best["steps"], best["lower"]),
                         ("bcsstk14-binary", 201885, 194537, 182552))
        self.assertEqual(sc.memory(self.rows["loop-112"]), (678, 8))

    def test_mutations(self):
        for field, value in (("inputs", ""), ("slots", 0), ("outside", 10**7), ("fixed", -1),
                             ("base_residue", 0), ("queries", 10), ("lower_at", 0), ("score", 0),
                             ("rule", 6), ("adjustment", 0), ("steps", 1), ("lower", 400000),
                             ("terms", 1), ("header", 2)):
            with self.subTest(field=field), self.assertRaises(ValueError):
                key = "bcsstk14-binary"
                sc.check_row(self.rows[key] | {field: value}, self.refs[key])
        with self.assertRaises(ValueError):
            sc.index(list(self.rows.values())[:-1], self.refs)


if __name__ == "__main__":
    unittest.main()
