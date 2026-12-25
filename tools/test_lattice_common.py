"""Check the endpoint arithmetic without any external matrices."""
import csv
import unittest

import lattice_common as lc


class BoundaryAudit(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        with lc.PATH.open() as f:
            cls.rows = list(csv.DictReader(f))

    def test_geometry(self):
        cols = lc.columns(3, 4, [1, 2, 0, 2, 0, 0, 0, 0, -3, -3, 8, 8])
        self.assertEqual(cols, [(3, 0), (3, 1), (4,), (4, 1)])
        self.assertEqual(lc.geometry([]), (0, 0, 0, 0, 0, 0))
        self.assertEqual(lc.geometry([()] * 7), (7, 1, 1, 1, 28, 1))
        self.assertEqual(lc.geometry([()] * 257), (257, 1, 2, 3, 33152, 5))
        period = [()] * 3+[(2,)] * 125+[(3,)] * 123+[(4,)] * 5
        self.assertEqual(lc.geometry(period * 256), (65536, 1024, 4, 1024, 16744576, 4090))

    def test_candidates(self):
        refs = lc.index(self.rows)
        for order, expected in zip(lc.ARRANGEMENTS, (20, 29), strict=True):
            self.assertEqual(sum(int(r[order+"_candidates"]) < int(r[order+"_width"])
                                 for r in refs.values()), expected)
        self.assertEqual([int(refs["lock-700"]["original_"+k]) for k in lc.MEASURES],
                         [700, 181, 136, 378, 146560, 42228])
        for a, b in lc.lat.PAIRS:
            self.assertEqual(lc.arrangement(a), lc.arrangement(b))

    def test_corruption(self):
        for key in ("original_width", "original_edges", "ordered_residues", "original_candidates",
                    "ordered_width", "original_runs", "answer"):
            with self.subTest(field=key), self.assertRaises(ValueError):
                lc.index([r | {key: "0"} if r["case"] == "lock-700" else r for r in self.rows])
        for rows in (self.rows[:-1], self.rows+self.rows[:1]):
            with self.assertRaises(ValueError):
                lc.index(rows)


if __name__ == "__main__":
    unittest.main()
