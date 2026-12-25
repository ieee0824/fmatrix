"""Keep capacity breakpoints, five-candidate ties and the evaluation cohort fixed."""
import unittest

import contest_native as cn
import offer_common as oc


class Offers(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.refs = oc.archive()
        cls.limits = list(oc.budgets(cls.refs))

    def test_schedule(self):
        self.assertEqual(len(self.refs), 41)
        self.assertEqual(sum(4*int(x["m"]) for x in self.refs.values()), 210028)
        for host in (False, True):
            self.assertEqual(len(cn.names("offers", host)), 19+3*host)
            self.assertFalse(set(oc.controls(host)) & set(oc.TRIALS))
            self.assertEqual(len(oc.comparisons(host)), len(oc.TRIALS)*(13+3*host)+4)

    def test_budgets(self):
        for suite, size, faster, same, smaller in (("offerhb", 10, 2, 8, 3), ("frontier", 4, 1, 3, 4),
                                                   ("other", 27, 17, 10, 20)):
            rows = [r for r in self.limits if suite == (r["suite"] if r["suite"] in ("offerhb", "frontier")
                                                        else "other")]
            self.assertEqual(len(rows), size)
            self.assertEqual(sum(r["new_steps"] < r["old_steps"] for r in rows), faster)
            self.assertEqual(sum(r["new_steps"] == r["old_steps"] for r in rows), same)
            self.assertEqual(sum(r["saved_io_B"] > 0 for r in rows), smaller)
        for name, expected in oc.BUDGETS.items():
            r = self.refs[name]
            self.assertEqual(oc.bill(r, "cap-min")+oc.bill(r, "cap-near"), expected)

    def test_rejection(self):
        r = self.refs["budget-96"]
        for k, v in (("distance", 0), ("extra", 1800), ("cap-min_sets", 1), ("cap-near_steps", 0),
                     ("row-choice_direct", 1), ("prune-choice_steps", 0)):
            with self.subTest(k=k), self.assertRaises(ValueError):
                oc.validate(r | {k: v})
        with self.assertRaises(ValueError):
            oc.index(list(self.refs.values())[:-1])


if __name__ == "__main__":
    unittest.main()
