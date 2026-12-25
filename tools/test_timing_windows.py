import unittest
from datetime import datetime, timedelta, timezone

import timing_windows as audit


def series():
    start = datetime(2026, 12, 25, tzinfo=timezone.utc)
    for i in range(4):
        yield dict(mode="rebase", window=i, start=(start+timedelta(milliseconds=i)).isoformat(),
                   wall_ns=1000000, cpu_ns=950000, thread_ns=1050000, pre_ns=1000000, post_ns=1100000)


class TimingWindows(unittest.TestCase):
    def test_limits_and_overlap(self):
        rows = list(series())
        rows[0]["thread_ns"] += 1
        rows[0]["post_ns"] += 1
        rows[2]["cpu_ns"] -= 1
        first, end = audit.summarize("rebase", rows, 4)
        self.assertEqual([first[k] for k in ("cpu_outside_5", "thread_outside_5", "probe_over_110",
                                             "any_flag")], [1, 1, 1, 2])
        with self.assertRaisesRegex(ValueError, "overlapping"):
            audit.summarize("rebase-repeat", rows, 4, end)
        rows[1]["wall_ns"] += 1000
        with self.assertRaisesRegex(ValueError, "overlapping"):
            audit.summarize("rebase", rows, 4)

    def test_count_and_timezone(self):
        rows = list(series())
        with self.assertRaisesRegex(ValueError, "batch count"):
            audit.summarize("rebase-repeat", rows, 5)
        rows[0]["start"] = "2026-12-25T00:00:00"
        with self.assertRaisesRegex(ValueError, "not UTC"):
            audit.summarize("rebase", rows, 4)


if __name__ == "__main__":
    unittest.main()
