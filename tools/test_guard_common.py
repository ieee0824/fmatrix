"""No-growth plan and I/O regressions, with no emulator or CPU timing."""
import unittest

import contest_native as runner
import guard_common as gd
import price_common as pc


class GuardTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.refs = gd.archive()

    def test_pairs(self):
        self.assertEqual(len(self.refs), 31)
        self.assertEqual(sum(4*int(r["m"]) for r in self.refs.values()), 99580)
        for native in (False, True):
            names = runner.names("guard", native)
            self.assertEqual(len(names), 14+3*native)
            self.assertEqual(set(names), set(gd.controls(native)) | set(gd.TRIALS))
            self.assertTrue(set(gd.controls(native)).isdisjoint(gd.TRIALS))
            pairs = runner.comparisons("guard", native)
            self.assertEqual(len(pairs), 25+6*native)
            self.assertEqual(len(pairs), len(set(pairs)))
            self.assertTrue(all(a != b and a in names and b in names for a, b in pairs))

    def test_two_resources(self):
        for n, chosen, cost, safe in (
                ("2x6", "share-traffic", (13, 33), (12, 36)),
                ("10x2", "share-256", (17, 61), (20, 60)),
                ("11x2", "share-256", (18, 66), (18, 66)),
                ("recut", "share-256", (21, 73), (24, 70))):
            for copies in (1, 128):
                r = self.refs[f"guard-{copies}-{n}"]
                self.assertEqual(gd.resolve(r, "prune-choice"), chosen)
                self.assertEqual(pc.scores(r, chosen)[:2], tuple(x*copies for x in cost))
                after = gd.resolve(r, "guard-choice")
                self.assertEqual(pc.scores(r, after)[:2], tuple(x*copies for x in safe))
        r = self.refs["guard-1-10x2"]
        self.assertEqual(241*pc.scores(r, "share-guard")[2], 260*pc.scores(r, "share-balanced")[2])

    def test_mutations(self):
        r = self.refs["guard-1-recut"]
        for field in ("guarded", "share-guard_sets", "share-guard_direct",
                      "share-guard_steps", "share-guard_build", "slots"):
            with self.subTest(field=field), self.assertRaises(ValueError):
                gd.validate(r | {field: "0"})
        # The unconstrained optimum really is faster here, but exceeds
        # the logical traffic limit. Do not accept it under the new policy.
        spoof = r | {"share-guard_"+f: r["share-balanced_"+f] for f in pc.DETAIL}
        with self.assertRaisesRegex(ValueError, "direct budget"):
            gd.validate(spoof)


if __name__ == "__main__":
    unittest.main()
