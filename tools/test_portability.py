"""Boundary examples for directions, not an emulator-to-wall-time conversion."""
import csv
from pathlib import Path
import tempfile
import unittest

import portability as p


class Portability(unittest.TestCase):
    def test_five_percent_is_symmetric_even_for_large_counts(self):
        for n in (1, 3, 10**18):
            self.assertEqual(p.direction(20*n, 21*n), "method")
            self.assertEqual(p.direction(21*n, 20*n), "reference")
            self.assertEqual(p.direction(20*n, 21*n-1), "close")
            self.assertEqual(p.direction(21*n-1, 20*n), "close")
        with self.assertRaisesRegex(ValueError, "positive"):
            p.direction(0, 1)

    def test_reverse_uses_the_median_of_reciprocals(self):
        def sample(time):
            return dict(wall_ns=time, cpu_ns=time, thread_ns=time, pre_ns=1000, post_ns=1000,
                        probe_reps=1, reps=1, products=1, groups=0, left_B=18, work_B=24)
        block = {(i, d): {"a": sample(100), "b": sample(80 if i < 3 else 111)}
                 for i in range(6) for d in (0, 1)}
        guest = {"a": {"fresh_insns": 20, "left_work_B": 100},
                 "b": {"fresh_insns": 21, "left_work_B": 200}}
        r = p.compare({"suite": "tiny"}, "study", "sample", "a", "b", guest, [block]*4)
        self.assertEqual((r["guest"], r["host"], r["passed"]), ("method", "reference", 24))
        self.assertLess(1/float(r["speed"]), 1.05)
        self.assertGreater(float(r["reverse_speed"]), 1.05)
        self.assertEqual((r["host_B"], r["ref_host_B"]), (42, 42))

    def test_near_ties_and_load_failures_stay_in_the_denominator(self):
        rows = [dict(study="s", method="a", reference="b", guest=x, host=y)
                for x in ("method", "reference", "close") for y in ("method", "reference", "low", "weak")]
        result = p.summarize(rows)
        self.assertEqual((result["problems"], result["guest_gap"], result["guest_close"]), (12, 8, 4))
        self.assertEqual([result[k] for k in ("agree", "opposite", "weak", "low")], [2]*4)
        self.assertEqual([result["close_"+k] for k in ("method", "reference", "weak", "low")], [1]*4)
        low = dict(enough=0, passed=9)
        self.assertEqual(p.winner(low, low), "low")
        with self.assertRaisesRegex(ValueError, "asymmetric"):
            p.winner(low, low | dict(passed=8))

    def test_guest_join_rejects_extra_missing_or_changed_rows(self):
        base = {k: "1" for k in p.repeat.DATA}
        rows = [base | dict(case="one", method=m) for m in p.bench.names("rebase", False)]
        with tempfile.TemporaryDirectory() as folder:
            def read(items):
                with (Path(folder)/"summary.csv").open("w", newline="") as f:
                    writer = csv.DictWriter(f, list(rows[0]))
                    writer.writeheader()
                    writer.writerows(items)
                return p.guest(Path(folder), "rebase", {"one": base})
            self.assertEqual(len(read(rows)["one"]), len(rows))
            for broken in (rows[1:], rows+rows[:1], rows[:-1]+[rows[-1] | dict(answer="changed")]):
                with self.assertRaises(ValueError):
                    read(broken)


if __name__ == "__main__":
    unittest.main()
