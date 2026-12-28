"""Audit count-only and reuse evidence for the endpoint experiment."""
from collections import Counter
import unittest

from analyze import FOCUS, SETUP_FAMILIES
from build_probe import event0, frame_layout, inventory
from effects import bands
from reuse import ALTERNATING_TOTALS
from row_alternating_arm import BANDS, NAMES, ROOT, read, verify
from schedule import header


class AlternatingBoard(unittest.TestCase):
    def test_registered_cases(self):
        rows = inventory(offline=True,suite="alternating")
        self.assertEqual(frame_layout("alternating"),frame_layout("octets"))
        self.assertEqual(event0("alternating"),"dep")
        self.assertEqual(header("alternating"),header("duo"))
        self.assertIn("alternating",SETUP_FAMILIES)
        fixed = FOCUS["alternating"].split()
        self.assertEqual(len(set(fixed)),11)
        self.assertTrue(set(ALTERNATING_TOTALS)<=set(fixed))
        self.assertEqual(Counter(bands("alternating",r["case"],r["m"]) for r in rows),BANDS)
        for r in rows:
            self.assertEqual(r["code"],36)
            self.assertEqual(tuple(m["method"] for m in r["methods"]),NAMES)
            for pair in fixed:
                self.assertTrue(set(pair.split("/"))<=set(NAMES))
        with self.assertRaises(ValueError):
            bands("alternating","alternating-piece5-509",0)

    def test_counters(self):
        jobs = {r["case"]:(None,r,{}) for r in read(ROOT/"cases.csv")}
        counts = {(r["case"],r["phase"],r["method"]):r for r in read(ROOT/"arm/counts.csv")}
        for c,(_,r,_) in jobs.items():
            self.assertEqual(bands("alternating",c,r["m"]),r["band"])
        verify(jobs,counts)


if __name__=="__main__":
    unittest.main()
