import unittest

from tern_series import aggregate, calculate, classify, contrasts


class TernSeriesTests(unittest.TestCase):
    def test_all_clocks_and_rejections(self):
        self.assertEqual(classify(True, [1.05, 1.1]), "held")
        self.assertEqual(classify(True, [1/1.05, 0.8]), "held")
        self.assertEqual(classify(True, [1.06, 1.1]), "faster")
        self.assertEqual(classify(True, [0.92, 0.94]), "slower")
        self.assertEqual(classify(False, []), "insufficient")
        def run(*observations):
            data = {("mul", "case", 128, 128, 1, "auto", "dense"): observations}
            detail, stats = aggregate(data)
            self.assertEqual(stats[0][detail[0]["result"]], 1)
            return detail[0]
        a = dict(raw=[1.2]*3, clean=[1.2]*3, pairs=3, a_ns=1, b_ns=1.2)
        self.assertEqual(run(a, a, a)["result"], "faster")
        self.assertEqual(run(a, dict(a, clean=[1.2, 1.2, 0.93]), a)["result"], "held")
        rejected = run(a, dict(a, pairs=1), a)
        self.assertEqual(rejected["raw"], "1.200000")
        self.assertEqual(rejected["clean"], "")
        self.assertEqual(rejected["result"], "insufficient")
        self.assertEqual(run(a, dict(a, pairs=0, clean=[]))["result"], "insufficient")

    def test_comparators(self):
        self.assertIn("auto/vec8", contrasts("streaming", 1))
        self.assertNotIn("auto/vec8", contrasts("streaming", 4))
        self.assertIn("auto/four", contrasts("lanes", 2))
        with self.assertRaises(ValueError):
            contrasts("invalid", 1)

    def test_trials(self):
        for suite in ("lanes", "tails", "repeat", "streaming"):
            with self.subTest(suite=suite):
                calculate(suite, True)


if __name__ == "__main__":
    unittest.main()
