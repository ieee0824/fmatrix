"""Check that fixed-size column recipes do not change any of the controls."""
from collections import Counter
import unittest

from analyze import FOCUS, SETUP_FAMILIES
from build_probe import INTEGRATED, checked_size, event0, frame_layout, inventory
from effects import bands
from row_arbor_arm import NAMES, ROOT, host, jobs_for, read, verify
from schedule import header
from reuse import ARBOR_TOTALS


class ArborBoard(unittest.TestCase):
    def test_registered_cases(self):
        rows = inventory(offline=True,suite="arbor")
        self.assertEqual(frame_layout("arbor"),frame_layout("turns"))
        self.assertEqual(event0("arbor"),"dep")
        self.assertEqual(header("arbor"),header("duo"))
        self.assertIn("arbor",SETUP_FAMILIES)
        self.assertNotIn("arbor",INTEGRATED)
        fixed = FOCUS["arbor"].split()
        self.assertEqual(len(set(fixed)),20)
        self.assertTrue(set(ARBOR_TOTALS)<=set(fixed))
        for pair in fixed:
            self.assertTrue(set(pair.split("/"))<=set(NAMES))
        self.assertEqual(Counter(bands("arbor",r["case"],r["m"]) for r in rows),host.BANDS)
        for r in rows:
            self.assertEqual(r["code"],40)
            self.assertEqual(tuple(m["method"] for m in r["methods"]),NAMES)
            m = r["m"]
            self.assertEqual(r["size"]-checked_size(m,128,"turns"),(4*m+31)&~31)
        for name in ("arbor-held-unknown-509","corpus-uci-tic","arbor-alternating-piece3-509"):
            with self.assertRaises(ValueError):
                bands("arbor",name,0)
        for m,k in ((271,128),(272,127)):
            with self.assertRaises(ValueError):
                checked_size(m,k,"arbor")
        self.assertEqual(checked_size(272,128,"arbor")-checked_size(272,128,"turns"),1088)

    def test_counters(self):
        jobs = jobs_for(offline=True)
        for c,(_,r,_) in jobs.items():
            self.assertEqual(bands("arbor",c,r["m"]),r["band"])
        counts = {(r["case"],r["phase"],r["method"]):r for r in read(ROOT/"arm/counts.csv")}
        verify(jobs,counts)


if __name__=="__main__":
    unittest.main()
