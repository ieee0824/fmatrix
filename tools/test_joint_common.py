"""Independent promotions of the mixed value/window study."""
import copy
import unittest

from armprobe import joint
import contest_common as cm
import contest_native as bench
import joint_common as jc


class Mixed(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.refs = jc.archive()

    def test_coverage_and_controls(self):
        self.assertEqual(len(self.refs), 123)
        self.assertEqual(sum(int(r["m"])*4 for r in self.refs.values()), 165932)
        self.assertEqual(sum(cm.cohort(r["suite"]) == "known66" for r in self.refs.values()), 66)
        for native in (False, True):
            names = bench.names("joint", native)
            self.assertEqual(len(names), 17+3*native)
            self.assertEqual(bench.names("joint", False), joint.NAMES)
            self.assertEqual(len(jc.controls(native)), 12+3*native)
            self.assertFalse(set(jc.controls(native)) & set(jc.TRIALS))
            self.assertTrue(all((a, b) in bench.comparisons("joint", native)
                                for a in jc.TRIALS for b in jc.controls(native)))

    def test_no_silent_changes(self):
        target = "blend-12-repeat"
        r = self.refs[target]
        self.assertEqual((r["mixed"], r["folded"], r["exact_B"]), ("129", "129", "264708"))
        for k, value in (("exact_B", "264709"), ("windows_B", "2"), ("spans", "0"),
                         ("triple", "130"), ("peak_nnz", "4097"), ("tested", "50000"),
                         ("folded", "130"), ("mode_B", "1"), ("rest_B", "1")):
            with self.subTest(field=k), self.assertRaises(ValueError):
                new = copy.copy(self.refs)
                new[target] = r | {k: value}
                jc.index(list(new.values()))
        old = self.refs["lock-700"]
        changed = old | {"inputs": "a"*64}
        with self.assertRaises(ValueError):
            jc.index(list((self.refs | {"lock-700": changed}).values()))
        with self.assertRaises(ValueError):
            jc.index(list(self.refs.values())[:-1])

    def test_unchanged_products_after_reordering(self):
        for width in (4, 12, 28):
            a, b, c = (self.refs[f"blend-{width}-{suffix}"] for suffix in ("repeat", "random", "scatter"))
            self.assertEqual((a["nnz"], a["answer"]), (c["nnz"], c["answer"]))
            self.assertNotEqual(a["inputs"], c["inputs"])
            self.assertNotEqual(a["answer"], b["answer"])
            self.assertEqual(a["run_B"], b["run_B"])
            self.assertLess(int(a["exact_B"]), min(int(a["modal_B"]), int(a["run_B"])))


if __name__ == "__main__":
    unittest.main()
