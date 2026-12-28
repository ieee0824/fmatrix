"""No free dense copy, no duplicate setup charge, and one raw input in memory."""
from collections import Counter
from itertools import product
import unittest

from analyze import FOCUS, SETUP_FAMILIES, analyze
from build_probe import event0, inventory
from effects import bands, compare
from row_opening_arm import ROOT, NAMES, octets, read, verify
from schedule import PAIRS, PASSES


class Opening(unittest.TestCase):
    def test_inventory(self):
        cases = inventory(offline=True,suite="opening")
        self.assertEqual(event0("opening"),"dep")
        self.assertNotIn("opening",SETUP_FAMILIES)
        self.assertEqual(Counter(bands("opening",c["case"],c["m"]) for c in cases),octets.BANDS)
        self.assertEqual(len(FOCUS["opening"].split()),15)
        jobs = {r["case"]:(None,r,{}) for r in read(ROOT/"cases.csv")}
        counts = {(r["case"],r["phase"],r["method"]):r for r in read(ROOT/"arm/counts.csv")}
        verify(jobs,counts)
        for c in cases:
            self.assertEqual(c["code"],37)
            self.assertEqual(tuple(t["method"] for t in c["methods"]),NAMES)
            for t in c["methods"]:
                self.assertEqual(t["insns"],sum(int(counts[c["case"],p,t["method"]]["insns"])
                                                for p in ("setup","full")))

    def test_single_charge(self):
        c = inventory(offline=True,suite="opening")[0]
        key = c["case"]
        samples = {}
        for t in c["methods"]:
            name = t["method"]
            for i,j,k in product(range(1,PASSES+1),range(1,PAIRS+1),range(2)):
                u = 1 if name=="word4" else 2
                samples[key,name,i,j,k] = dict(ns=1000000*u,cycles=700000*u,bad=False,product_miss=10,
                    product_dep=24,reps=t["reps"],setup_flags=0,setup_us=99000 if name=="word4" else 0)
        times,pairs,_ = analyze([c],[samples,samples],True)
        detail = {(r["case"],r["method"]):r for r in times}
        contrasts = {(r["case"],r["method"],r["reference"]):r for r in pairs}
        effect = compare("opening",detail,contrasts,2)["effects"][0]
        self.assertEqual((effect["method"],effect["reference"]),("word4","dense"))
        self.assertEqual(float(effect["speed1"]),2.)
        self.assertEqual(effect["result"],"faster")
        self.assertEqual((effect["setup_ratio1"],effect["saved_us2"],effect["first_win_all"]),("","",""))
        for method,field in (("word4","stored_and_work_B"),("dense","reference_B")):
            t = next(m for m in c["methods"] if m["method"]==method)
            self.assertEqual(effect[field],128*c["m"]+t["allocated"]+t["work"])
