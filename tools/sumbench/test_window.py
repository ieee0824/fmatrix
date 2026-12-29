"""Run directly with python3 -B tools/sumbench/test_window.py."""
import sys
import unittest
from pathlib import Path
from unittest.mock import patch

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
from sumbench import window


def samples(*pass_flags):
    return [dict(phase="product", series=8, job=0, case="two", n=1,
                 attempt=j, index=i, reps=100,
                 wall_ns=100 if i < 28 else (110 if ok else 111))
            for j, ok in enumerate(pass_flags) for i in range(32)]


def run(values, duplicate=2):
    runs = [{("two", 1): {"cut": [{"job": 0, "reps": 2}],
                           "duplicate": [{"reps": duplicate}]}}]
    with patch.object(window.pairs, "table", return_value=values):
        return window.check(["data.csv"], runs, "product", [8], "cut")


class TestWindow(unittest.TestCase):
    def test_gate(self):
        for flags in [(True,), (False, True), (False,) * 4, (False,) * 3 + (True,)]:
            rows, checks = run(samples(*flags))
            self.assertEqual([r["passed"] for r in rows], list(flags))
            self.assertEqual(checks[0]["two", 1], flags[-1])
            votes = window.screen([dict(case="two", n=1, result="faster")], checks)
            self.assertEqual(votes[0]["result"], "faster" if flags[-1] else "held")
            self.assertEqual(votes[0]["without_window"], "faster")

    def test_reject(self):
        for rows in [[], samples(True)[1:], samples(False), samples(True, True),
                     samples(False, False, False), samples(*(5*[False]))]:
            with self.assertRaises(ValueError):
                run(rows)
        with self.assertRaises(ValueError):
            run(samples(True), duplicate=3)


if __name__ == "__main__":
    unittest.main()
