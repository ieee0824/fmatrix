"""Cost model tests independent of current CPU timings or a new emulation."""
import unittest

import contest_common as cm
import contest_native as nc
import price_common as pc
from share_bound import local


class Prices(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.refs = pc.archive()

    def test_size(self):
        self.assertEqual(len(self.refs), 60)
        self.assertEqual(sum(int(r["m"])*4 for r in self.refs.values()), 505896)
        for r in self.refs.values():
            self.assertEqual(cm.cohort(r["suite"]), r["suite"])
        for native in (False, True):
            self.assertEqual(len(nc.names("price", native)), 17+3*native)
            self.assertEqual(len(pc.controls(native)), 14+3*native)
            self.assertFalse(set(pc.controls(native)) & set(pc.TRIALS))
            pairs = pc.comparisons(native)
            self.assertEqual(len(set(pairs)), len(pairs))
            self.assertTrue(all((x, y) in pairs for x in pc.TRIALS for y in pc.controls(native)))

    def test_limits(self):
        self.assertEqual(local(2, 7)[:2], ((14, 42), (14, 36)))
        self.assertEqual(local(11, 2)[:2], ((18, 66), (22, 66)))
        for name, cc, aa, hh in (
            ("conflict-96-10", (22980, 109140), (38505, 103065), (23150, 108410)),
            ("conflict-96-32", (28260, 135540), (38835, 104715), (28430, 134370)),
            ("conflict-96-37", (29460, 141540), (38910, 105090), (38910, 105090)),
            ("conflict-96-78", (39300, 190740), (39525, 108165), (39525, 108165)),
            ("conflict-252-10", (62370, 296730), (104805, 280125), (62540, 296000)),
            ("conflict-252-78", (105210, 510930), (105825, 285225), (105825, 285225)),
        ):
            for x, expected in zip(pc.price.MENU[1:4], (cc, aa, hh), strict=True):
                self.assertEqual(pc.scores(self.refs[name], x)[:2], expected)

    def test_selection(self):
        r = self.refs["loop-112"]
        self.assertEqual(pc.choice(r), "share-256")
        self.assertEqual(pc.lower_bound(r)+pc.FIXED, 3364)
        self.assertEqual(pc.detail(r, "share-a32")[-1]+pc.FIXED, 5138)
        self.assertEqual(pc.detail(r, "share-choice")[-1]+pc.FIXED, 3364)
        self.assertEqual(pc.memory(r, "share-choice"), (678, 8))
        self.assertEqual(pc.memory(r, "share-a32"), (896, 0))
        self.assertEqual(pc.detail(self.refs["loop-113"], "share-a32")[0], 1)

    def test_reject_mutation(self):
        for name, field in (("loop-112", "chosen"), ("loop-112", "share-256_steps"),
                            ("lock-700", "answer"), ("conflict-96-10", "share-direct_chunks"),
                            ("conflict-96-32", "share-balanced_refs"), ("mnist-1-slice", "slots"),
                            ("conflict-252-78", "share-traffic_build"), ("bcsstk14-binary", "share-a32_steps")):
            with self.subTest(name=name, field=field), self.assertRaises(ValueError):
                rows = self.refs | {name: self.refs[name] | {field: "0"}}
                pc.index(list(rows.values()))


if __name__ == "__main__":
    unittest.main()
