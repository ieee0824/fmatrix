"""Recompute the signed controls without running the multiplication kernels."""
import unittest

from armprobe import scale
import contest_common as cm
import contest_native as bench
import scale_common as sg


class Signed(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.refs = sg.archive()

    def test_fixed_controls(self):
        self.assertEqual(len(self.refs), 28)
        self.assertEqual(sum(4*int(r["m"]) for r in self.refs.values()), 84468)
        self.assertEqual(sum(int(r["eligible"]) for r in self.refs.values()), 20)
        for r in self.refs.values():
            self.assertEqual(cm.cohort(r["suite"]), r["suite"])
        for native in (False, True):
            self.assertEqual(len(bench.names("scale", native)), 17+3*native)
            self.assertEqual(len(sg.controls(native)), 11+3*native)
            self.assertFalse(set(sg.TRIALS) & set(sg.controls(native)))
            self.assertTrue(all((a, b) in sg.comparisons(native)
                                for a in sg.TRIALS for b in sg.controls(native)))
        r = self.refs["mnist-1-slice"]
        self.assertEqual((r["binary"], r["eligible"], r["mask_B"]), ("0", "1", "49970"))
        self.assertEqual(self.refs["scale-k16384"]["eligible"], "1")
        self.assertEqual(self.refs["scale-k16388"]["eligible"], "0")

    def test_mapping(self):
        for n in range(1, 5):
            order = scale.mapping(n)
            self.assertEqual(sorted(order), list(range(64)))
            for i in range(0, 48, 12):
                cells = [j//4 for j in order[i:i+12]]
                self.assertEqual(len(set(cells)), 12//n)
                self.assertTrue(all(cells.count(x) == n for x in cells))
            same = [self.refs[f"pop-{n}-{label}"] for label in ("positive", "negative", "varying")]
            self.assertEqual(len({r["answer"] for r in same}), 3)
            self.assertEqual({int(r["mask_B"]) for r in same}, {512+196608//n})

    def test_no_silent_changes(self):
        for case, field in (("mnist-1-slice", "inputs"), ("can-1072", "exact_B"),
                            ("pop-3-negative", "answer"), ("pop-2-positive", "cells"),
                            ("scale-k16388", "eligible"), ("scale-bytes", "mask_B"),
                            ("scale-bytes", "pos_B")):
            with self.subTest(case=case, field=field), self.assertRaises(ValueError):
                rows = self.refs | {case: self.refs[case] | {field: "1"}}
                sg.index(list(rows.values()))


if __name__ == "__main__":
    unittest.main()
