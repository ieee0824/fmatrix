"""Check one-pass schedules, sparse work and machine-code predictions."""
from collections import Counter
import unittest

from analyze import FOCUS, SETUP_FAMILIES, labels
from build_probe import event0, inventory, INTEGRATED
from effects import bands
from row_braid_arm import ROOT, NAMES, WIDTHS, op, read, verify


class Braid(unittest.TestCase):
    def test_inventory(self):
        cases = inventory(offline=True,suite="braid")
        self.assertIn("braid",INTEGRATED)
        self.assertNotIn("braid",SETUP_FAMILIES)
        self.assertEqual(event0("braid"),"dep")
        self.assertEqual(Counter(bands("braid",c["case"],c["m"]) for c in cases),op.octets.BANDS)
        self.assertEqual(len(FOCUS["braid"].split()),18)
        self.assertEqual(sum(g=="focus" for g,_,_ in labels(cases)),18)
        jobs = {r["case"]:(None,r,{}) for r in read(ROOT/"cases.csv")}
        counts = {(r["case"],r["phase"],r["method"]):r for r in read(ROOT/"arm/counts.csv")}
        verify(jobs,counts)
        for c in cases:
            self.assertEqual(c["code"],39)
            self.assertEqual(tuple(t["method"] for t in c["methods"]),NAMES)
            price = {t["method"]:t["insns"] for t in c["methods"]}
            ne = int(jobs[c["case"]][1]["nonempty32"])
            self.assertEqual(price["fold32"]-price["issue32"],1)
            self.assertEqual(price["carry32"]-price["issue32"],1+ne)
            self.assertEqual(price["pipe4"]-price["flat4"],2)
            self.assertEqual(price["pipe74"]-price["pipe67"],1919-c["m"])
            for t in c["methods"]:
                self.assertEqual(t["insns"],sum(int(counts[c["case"],p,t["method"]]["insns"])
                                                for p in ("setup","full")))
                if t["method"] in WIDTHS:
                    self.assertEqual(sum(WIDTHS[t["method"]]),32)
                    self.assertEqual(t["work"],sum(32<<u for u in WIDTHS[t["method"]]))
