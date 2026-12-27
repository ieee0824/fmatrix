"""Reject a spliced image list, a swapped receipt and overlapping clocks."""
from datetime import datetime, timedelta, timezone
import unittest

from checkpoint import BASE, intervals, read, results, validate_suite


class Checkpoint(unittest.TestCase):
    def test_intervals(self):
        t = datetime(2026,12,27,tzinfo=timezone.utc)
        unit = timedelta(minutes=1)
        intervals([(t+unit,t+2*unit,"b"),(t,t+unit,"a")])
        for bad in ([],[(t,t,"empty")],[(t+unit,t,"reversed")],
                    [(t,t+unit,"a"),(t,t+2*unit,"b")]):
            with self.assertRaises(ValueError):
                intervals(bad)

    def test_receipts(self):
        pins = {r["family"]:r for r in read(BASE/"replays.csv")}
        validate_suite(pins,False)
        self.assertEqual(len(list(results("paint",pins["paint"],False))),2)
        with self.assertRaises(ValueError):
            list(results("paint",pins["colex"],False))
        for k,v in (("sha256","f"*64),("roster","a"*64),("checked","1"),("source","bad")):
            prior = pins["paint"]
            pins["paint"] = dict(prior,**{k:v})
            with self.assertRaises(ValueError):
                validate_suite(pins,False)
            pins["paint"] = prior


if __name__=="__main__":
    unittest.main()
