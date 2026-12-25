"""Adversarial mixed pricing cases using only archived rows."""
import unittest

import contest_common as cm
import contest_native as nc
import share_common as sh


class ShareAudit(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.rows = sh.archive()

    def test_design(self):
        self.assertEqual(len(self.rows), 51)
        self.assertEqual(sum(int(r["m"])*4 for r in self.rows.values()), 132012)
        for r in self.rows.values():
            self.assertEqual(cm.cohort(r["suite"]), r["suite"])
        for native in (False, True):
            self.assertEqual(len(nc.names("share", native)), 33+3*native)
            self.assertEqual(len(sh.controls(native)), 29+3*native)
            self.assertFalse(set(sh.controls(native)) & set(sh.TRIALS))
            pairs = sh.comparisons(native)
            self.assertEqual(len(set(pairs)), len(pairs))
            self.assertTrue(all((x, y) in pairs for x in sh.TRIALS for y in sh.controls(native)))

    def test_price_split(self):
        trap = self.rows["share-trap"]
        self.assertEqual(sh.costs(trap, "share-after"), (24, 72))
        self.assertEqual(sh.costs(trap, "share-256"), (23, 75))
        self.assertEqual(sh.costs(trap, "share-traffic"), (24, 70))
        self.assertEqual(sh.bill(trap, "share-256"), (3, 1, 2, 8, 8))
        self.assertEqual(sh.bill(trap, "share-traffic"), (2, 1, 3, 4, 12))
        r = self.rows["mnist-1-slice"]
        self.assertEqual(sh.memory(r, "share-256"), (50916, 4992))
        self.assertEqual(sh.memory(r, "share-traffic"), (51424, 6448))

    def test_boundary(self):
        for n, h in ((2047, 8), (2048, 16)):
            r = self.rows["share-max-"+str(n)]
            self.assertEqual(int(r["slots"]), h)
            self.assertEqual(sh.bill(r, "share-4"), (n, n, 2*n, 8*n, 0))
            self.assertEqual(sh.memory(r, "share-4"), (4*h+22*n, 8*n))

    def test_traffic(self):
        r = self.rows["share-trap"]
        # 32 header bytes and 150 objective bytes, including one 8-byte store.
        trial = dict(case=r["case"], phase="fresh", method="share-256", m=8, dst_read_B=0, dst_write_B=128,
                     work_B=8, work_read_B=64, read_B=174, write_B=136)
        sh.check_traffic(trial, r)
        for change in ({"work_read_B": 0}, {"read_B": 173}, {"write_B": 135}, {"dst_write_B": 129}):
            with self.assertRaises(ValueError):
                sh.check_traffic(trial | change, r)

    def test_reject_mutation(self):
        for name, field in (("lock-700", "answer"), ("494-bus-sign", "groups"),
                            ("share-trap", "share-direct_direct"), ("share-max-2048", "slots"),
                            ("share-ties", "share-256_sets"), ("share-ties", "share-traffic_refs"),
                            ("share-max-2047", "share-4_terms"), ("share-trap", "cut-inc_terms")):
            with self.subTest(name=name, field=field), self.assertRaises(ValueError):
                rows = self.rows | {name: self.rows[name] | {field: "0"}}
                sh.index(list(rows.values()))


if __name__ == "__main__":
    unittest.main()
