"""Check the common operands and cost model before interpreting sign comparisons."""
from collections import Counter
import unittest

from analyze import FOCUS, SETUP_FAMILIES
from build_probe import INTEGRATED, event0, frame_layout, inventory
from effects import bands
from row_overlap_arm import NAMES, ROOT, jobs_for, read, turns, verify
from reuse import OVERLAP_TOTALS
from schedule import header


class OverlapBoard(unittest.TestCase):
    def test_registered_cases(self):
        rows = inventory(offline=True,suite="overlap")
        self.assertEqual(frame_layout("overlap"),frame_layout("turns"))
        self.assertEqual(event0("overlap"),"dep")
        self.assertEqual(header("overlap"),header("duo"))
        self.assertIn("overlap",SETUP_FAMILIES)
        self.assertNotIn("overlap",INTEGRATED)
        fixed = FOCUS["overlap"].split()
        self.assertEqual(len(set(fixed)),19)
        self.assertTrue(set(OVERLAP_TOTALS)<=set(fixed))
        for pair in fixed:
            self.assertTrue(set(pair.split("/"))<=set(NAMES))
        self.assertEqual(Counter(bands("overlap",r["case"],r["m"]) for r in rows),turns.BANDS)
        for r,prior in zip(rows,inventory(offline=True,suite="turns"),strict=True):
            self.assertEqual(r["code"],41)
            self.assertEqual(tuple(m["method"] for m in r["methods"]),NAMES)
            for k in ("m","k","case","size"):
                self.assertEqual(r[k],prior[k])
        with self.assertRaises(ValueError):
            bands("overlap","turns-piece5-509",0)

    def test_counters(self):
        jobs = jobs_for(offline=True)
        counts = {(r["case"],r["phase"],r["method"]):r for r in read(ROOT/"arm/counts.csv")}
        for c,(_,r,_) in jobs.items():
            self.assertEqual(bands("overlap",c,r["m"]),r["band"])
            def insns(name):
                return int(counts[c,"full",name]["insns"])
            # Three fixed dispatch instructions separate the calls.
            self.assertEqual(insns("stagger")-insns("window"),3)
            self.assertEqual(insns("aligned")-insns("tuned"),9*int(r["better"]))
        verify(jobs,counts)


if __name__=="__main__":
    unittest.main()
