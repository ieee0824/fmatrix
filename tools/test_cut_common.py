"""Guard the support bill and control names without rebuilding source matrices."""
import unittest

import contest_common as cm
import contest_native as nc
import cut_common as cc


class CutAudit(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.rows = cc.archive()

    def test_cases(self):
        self.assertEqual(len(self.rows), 47)
        self.assertEqual(sum(int(r["m"])*4 for r in self.rows.values()), 131864)
        for r in self.rows.values():
            self.assertEqual(cm.cohort(r["suite"]), r["suite"])
        for native in (False, True):
            self.assertEqual(len(nc.names("cut", native)), 25+3*native)
            self.assertEqual(len(cc.controls(native)), 22+3*native)
            self.assertFalse(set(cc.controls(native)) & set(cc.TRIALS))
            self.assertTrue(all((a, b) in cc.comparisons(native)
                                for a in cc.TRIALS for b in cc.controls(native)))

    def test_capacity(self):
        self.assertEqual(cc.memory(self.rows["mnist-1-slice"], "cut-dp256"), (53558, 9920))
        self.assertEqual(cc.memory(self.rows["lock-700"], "cut-dp256")[0]+
                         cc.memory(self.rows["lock-700"], "cut-dp256")[1], 13840)
        self.assertEqual(cc.bill(self.rows["cut-limit-4"], "cut-4")[1], 65536)
        self.assertEqual([(r["case"], m) for r in self.rows.values() for m in cc.cut.CUT
                          if cc.bill(r, m)[1] > 65536], [("cut-limit-9", "cut-4")])
        fallback = self.rows["cut-limit-9"]
        self.assertEqual(cc.memory(fallback, "cut-4"), (int(fallback["csr_B"]), 0))

    def test_traffic(self):
        r = self.rows["mnist-1-slice"]
        trial = dict(case=r["case"], phase="fresh", method="cut-dp256", m=512, dst_read_B=0, dst_write_B=8192,
                     work_B=9920, work_read_B=173096, write_B=18112)
        cc.check_traffic(trial, r)
        for change in ({"work_read_B": 0}, {"write_B": 18111}, {"dst_write_B": 8193}):
            with self.assertRaises(ValueError):
                cc.check_traffic(trial | change, r)

    def test_reject_mutation(self):
        for name, field in (("lock-700", "answer"), ("494-bus-sign", "groups"),
                            ("width-two-shuffle", "cut-dp256_refs"),
                            ("cut-limit-4", "cut-4_pieces"), ("cut-every-byte", "cut-inc_terms")):
            with self.subTest(name=name, field=field), self.assertRaises(ValueError):
                rows = self.rows | {name: self.rows[name] | {field: "0"}}
                cc.index(list(rows.values()))


if __name__ == "__main__":
    unittest.main()
