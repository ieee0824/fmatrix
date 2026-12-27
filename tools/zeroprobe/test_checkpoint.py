"""Reject a spliced image list, a swapped receipt and overlapping clocks."""
from datetime import datetime, timedelta, timezone
import unittest

from checkpoint import BASE, MEASURED_THROUGH, NAMES, intervals, read, results, validate_suite


class Checkpoint(unittest.TestCase):
    def test_intervals(self):
        t = datetime(2026,12,27,tzinfo=timezone.utc)
        unit = timedelta(minutes=1)
        intervals([(t+unit,t+2*unit,"b"),(t,t+unit,"a")])
        for bad in ([],[(t,t,"empty")],[(t+unit,t,"reversed")],
                    [(t,t+unit,"a"),(t,t+2*unit,"b")]):
            with self.assertRaises(ValueError):
                intervals(bad)

    def test_published_range(self):
        # The QEMU roster has a deliberately longer tail. A board record
        # is valid only if it refers to exactly the replayed binary.
        pins = {r["family"]:r for r in read(BASE/"replays.csv")}
        through = NAMES[:NAMES.index(MEASURED_THROUGH)+1]
        self.assertEqual(tuple(pins)[:len(through)],through)
        ledger = read(BASE/"runs.csv")
        self.assertEqual(tuple(dict.fromkeys(r["family"] for r in ledger)),through)
        actual = [record for name in through for record in results(name,pins[name],False)]
        frozen = [{k:str(v) for k,v in record.items()} for record in actual]
        self.assertEqual(ledger,frozen)
        intervals([(datetime.fromisoformat(r["began"]),datetime.fromisoformat(r["ended"]),
                    r["family"]) for r in ledger])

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
