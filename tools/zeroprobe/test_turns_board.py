"""Audit count-only and reuse evidence for the endpoint experiment."""
from collections import Counter
import unittest

from analyze import FOCUS, SETUP_FAMILIES
from build_probe import event0, frame_layout, inventory
from effects import bands
from reuse import TURNS_TOTALS
from row_turns_arm import BANDS, NAMES, ROOT, read, verify
from schedule import header


class TurnsBoard(unittest.TestCase):
    def test_registered_cases(self):
        rows = inventory(offline=True,suite="turns")
        self.assertEqual(frame_layout("turns"),frame_layout("octets"))
        self.assertEqual(event0("turns"),"dep")
        self.assertEqual(header("turns"),header("duo"))
        self.assertIn("turns",SETUP_FAMILIES)
        fixed = FOCUS["turns"].split()
        self.assertEqual(len(set(fixed)),15)
        self.assertTrue(set(TURNS_TOTALS)<=set(fixed))
        self.assertEqual(Counter(bands("turns",r["case"],r["m"]) for r in rows),BANDS)
        for r in rows:
            self.assertEqual(r["code"],38)
            self.assertEqual(tuple(m["method"] for m in r["methods"]),NAMES)
            for pair in fixed:
                self.assertTrue(set(pair.split("/"))<=set(NAMES))
        with self.assertRaises(ValueError):
            bands("turns","turns-piece5-509",0)

    def test_counters(self):
        jobs = {r["case"]:(None,r,{}) for r in read(ROOT/"cases.csv")}
        counts = {(r["case"],r["phase"],r["method"]):r for r in read(ROOT/"arm/counts.csv")}
        for c,(_,r,_) in jobs.items():
            self.assertEqual(bands("turns",c,r["m"]),r["band"])
        verify(jobs,counts)


if __name__=="__main__":
    unittest.main()
