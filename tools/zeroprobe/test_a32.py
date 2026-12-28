"""Freeze A32 dispatch, comparisons, bands and the signed correction traffic."""
from collections import Counter
import unittest

from analyze import FOCUS, SETUP_FAMILIES
from build_probe import event0, frame_layout, inventory
from effects import bands, setup_bands
from row_a32_arm import NAMES, ROOT, read
from row_a32_plan import actual, check
from row_a32_report import COMPARISONS, BANDS
from schedule import header


class A32Board(unittest.TestCase):
    def test_cases(self):
        cases = inventory(offline=True,suite="a32")
        self.assertEqual(frame_layout("a32"),frame_layout("hot"))
        self.assertEqual(event0("a32"),"dep")
        self.assertEqual(header("a32"),header("duo"))
        self.assertIn("a32",SETUP_FAMILIES)
        self.assertEqual(tuple(FOCUS["a32"].split()),COMPARISONS)
        self.assertEqual(Counter(bands("a32",r["case"],r["m"]) for r in cases),
                         Counter(public=14,columns=7,edge=6,interior=6,coverage=3))
        samples = []
        for c in cases:
            self.assertEqual(c["code"],34)
            self.assertEqual(tuple(m["method"] for m in c["methods"]),NAMES)
            for pair in COMPARISONS:
                a,b = pair.split("/")
                self.assertIn(a,NAMES)
                self.assertIn(b,NAMES)
                samples.append(dict(case=c["case"],method=a,reference=b,speed1="1.2",speed2="1.3",
                                    result="faster",arena_B=30,reference_arena_B=12,left_B=1,reference_left_B=1))
        self.assertEqual(len(setup_bands(samples,2,"a32")),len(COMPARISONS)*len(BANDS))
        with self.assertRaises(ValueError):
            bands("a32","a32-unknown-1",0)

    def test_plans(self):
        plans = {(p["case"],p["method"]):p for p in read(ROOT/"plans.csv")}
        full = {(p["case"],p["method"]):p for p in read(ROOT/"arm/counts.csv") if p["phase"]=="full"}
        self.assertEqual((len(plans),len(full)),(288,324))
        for case in read(ROOT/"cases.csv"):
            c = case["case"]
            self.assertEqual(bands("a32",c,0),case["band"])
            group = {md:plans[c,md] for md in NAMES[1:]}
            check(case,group)
            for name,p in group.items():
                r = full[c,name]
                self.assertEqual(int(r["insns"]),274+actual(case,p))
                traffic = 16*sum(int(x) for k in ("positive","negative") for x in p[k].split())
                self.assertEqual(int(r["dst_read_B"]),traffic)
                self.assertEqual(int(r["dst_write_B"]),traffic+16*int(case["m"]))
                self.assertEqual(int(r["allocated_B"]),0)


if __name__=="__main__":
    unittest.main()
