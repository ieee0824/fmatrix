"""Regression tests for the capacity-matched comparisons."""
import csv
import unittest

import contest_budget as cb


class Budget(unittest.TestCase):
    def test_reference_is_cheapest_among_exact_time_ties(self):
        for base in ("abc", "cba"):
            self.assertEqual(cb.control(base, dict(a=9, b=4, c=4), dict(a=7, b=7, c=7)), "b")
            self.assertEqual(cb.control(base, dict(a=9, b=4, c=4), dict(a=6, b=7, c=7)), "a")

    def test_under_all_is_not_a_win(self):
        sizes = dict(a=2, b=5)
        cost = dict(a=12, b=6, x=8)
        def compare(cap):
            return cb.compare("x", "ab", sizes | dict(x=cap), cost)
        x = compare(1)
        self.assertEqual((x["under_all"], x["candidates"], x["capped_reference"]), (1, 0, "none"))
        self.assertEqual((x["capped_ratio"], x["capped_win"]), ("NA", "NA"))
        y = compare(2)
        self.assertEqual((y["under_all"], y["candidates"], y["capped_reference"]), (0, 1, "a"))
        self.assertEqual((y["capped_win"], y["open_win"]), (1, 0))
        z = compare(5)
        self.assertEqual((z["candidates"], z["capped_reference"], z["capped_win"]), (2, "b", 0))
        samples = [("s", x), ("t", y), ("u", z)]
        refs = {k: dict(suite=v) for k, v in zip("stu", ("chain", "public", "public"))}
        out = cb.summarize(refs, samples)
        groups = {r["suite"]: r for r in csv.DictReader(out["budget-groups.csv"].splitlines())}
        self.assertEqual(groups["chain"]["capped_ratio"], "NA")
        self.assertEqual(groups["chain"]["capped_cases"], "0")
        g = groups["known66"]
        self.assertEqual((g["capped_cases"], g["under_all"], g["capped_win"]), ("2", "1", "1"))
        self.assertEqual(float(g["capped_ratio"]), (12/8+6/8)/2)

    def test_speed_and_load_boundaries(self):
        row = dict(enough=1, min_window="1.000001", speed="1.05", stable="1.05")
        self.assertTrue(cb.strong(row))
        for bad in (dict(enough=0, stable="NA"), dict(min_window="1"), dict(speed="1.04999"),
                    dict(stable="1.04999")):
            self.assertFalse(cb.strong(row | bad))

    def test_one_unstable_reference_prevents_beating_all(self):
        def sample(ns, bad):
            return dict(wall_ns=ns, cpu_ns=ns, thread_ns=ns//2 if bad else ns,
                        probe_reps=1, pre_ns=40, post_ns=40, reps=1, products=1,
                        groups=0, left_B=10, work_B=0)

        size = dict(x=10, a=10, b=10)
        time = dict(x=100, a=105, b=110)
        blocks = [{(i, d): {k: sample(t, k == "b" and w == 3) for k, t in time.items()}
                   for i in range(6) for d in range(2)} for w in range(4)]
        row = cb.compare("x", "ab", size, time, blocks)
        self.assertEqual((row["open_reference"], row["open_strong"], row["open_beats_all"]),
                         ("a", 1, 0))
        row = cb.compare("x", "ab", size | dict(b=11), time, blocks)
        self.assertEqual((row["capped_strong"], row["capped_beats_all"]), (1, 1))
        row = cb.compare("x", "ab", size | dict(x=9), time, blocks)
        self.assertEqual((row["capped_strong"], row["capped_beats_all"]), ("NA", "NA"))


if __name__ == "__main__":
    unittest.main()
