"""A preparation-only change must leave the product trace intact."""
import csv
from io import StringIO
import unittest

import contest_common as cm
import joint_common as jc
import state_report as sr


class StateReport(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        name = "partial-64-4"
        cls.ref = {name: jc.archive()[name]}
        with (cm.RESULTS/"chain-state"/"unified.csv").open() as f:
            cls.data = [r for r in csv.DictReader(f) if r["case"] == name]

    def replay(self, rows):
        return sr.render(StringIO(sr.csv_text(rows)), self.ref)

    def test_reference(self):
        out = self.replay(self.data)
        tab = list(csv.DictReader(StringIO(out["summary.csv"])))
        self.assertEqual(len(tab), 3)
        self.assertEqual({r["fresh_insns"] for r in tab}, {"15099"})
        self.assertEqual({r["left_insns"] for r in tab}, {"1554306", "1583104", "1761612"})
        self.assertTrue(all(int(r["left_insns"])+15099 == int(r["first_insns"]) for r in tab))
        totals = list(csv.DictReader(StringIO(out["totals.csv"])))
        self.assertEqual({r["suite"] for r in totals}, {"mixed", "all"})
        self.assertEqual({(r["method"], r["reference"]) for r in totals}, set(sr.PAIRS))
        self.assertEqual(len(totals), 6)

    def test_incomplete(self):
        for rows in (self.data[1:], self.data[:-2], self.data+self.data[1:2]):
            with self.assertRaises(ValueError):
                self.replay(rows)

    def test_detect_changed_product(self):
        for key in ("insns", "arena_B", "loads", "read_B", "stack_read_B", "model_mispredict",
                    "l1_rmiss", "retained_B", "write_B"):
            with self.subTest(counter=key), self.assertRaises(ValueError):
                bad = [r | {key: str(int(r[key])+1)}
                       if r["phase"] == "fresh" and r["method"] == "joint-state" else r for r in self.data]
                self.replay(bad)
        for key in ("arena_B", "retained_B"):
            with self.subTest(plan=key), self.assertRaises(ValueError):
                bad = [r | {key: str(int(r[key])+1)} if r["method"] == "joint-state" else r for r in self.data]
                self.replay(bad)


if __name__ == "__main__":
    unittest.main()
