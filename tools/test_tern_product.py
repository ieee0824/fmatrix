import csv
import gzip
import unittest

from tern_product import ROOT, audit, flag, paired, report


class TernProductTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        with gzip.open(ROOT/"pilot/mul1.csv.gz", "rt") as f:
            cls.rows = list(csv.DictReader(f))

    def test_archive(self):
        report("pilot", True)

    def test_bad_control(self):
        r = self.rows[0].copy()
        r["thread_ns"] = str(int(r["wall_ns"])*2)
        r["cpu_ns"] = r["wall_ns"]
        self.assertEqual(flag(r, 10**6), (True, False, False))
        self.assertTrue(flag(r, 1)[2])

    def test_fail_closed(self):
        for col, value in [("series", "2"), ("per_rep", "1"), ("method", "extra"),
                           ("sha256", "0"*64), ("work_B", "-1"), ("left_B", "1000000"),
                           ("thread_ns", "0"), ("position", "12345"), ("reps", "1")]:
            with self.subTest(column=col):
                rows = [dict(self.rows[0], **{col:value})] + self.rows[1:]
                with self.assertRaises(ValueError):
                    audit(rows, "pilot", "mul", 1, 4)
        with self.assertRaises(ValueError):
            audit(self.rows[:-1], "pilot", "mul", 1, 4)

    def test_drop_both_directions(self):
        sample = dict(per_rep="1", reps="10", flag=False)
        group = {(0, side): {"a":dict(sample, wall_ns="20"),
                             "b":dict(sample, wall_ns=wall)}
                 for side, wall in enumerate(["20", "80"])}
        group[0, 0]["b"]["flag"] = True
        self.assertEqual(paired(group, 1, "a", "b", "wall_ns", False), [2])
        self.assertEqual(paired(group, 1, "a", "b", "wall_ns", True), [])


if __name__ == "__main__":
    unittest.main()
