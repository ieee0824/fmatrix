"""The opposite-order controls share both the matrices and exact answers."""
from collections import Counter
import unittest

from analyze import FOCUS
from build_probe import inventory
from effects import bands, setup_bands
from row_compact import read
from row_suffixes_arm import NAMES,ROOT,LENGTHS


class SuffixBoard(unittest.TestCase):
    def test_profiles(self):
        cases = inventory(offline=True,suite="suffixes")
        self.assertEqual(Counter(bands("suffixes",r["case"],r["m"]) for r in cases),
                         dict(public=14,trap=7,reverse=3,local=3,plane=3))
        for c in cases:
            self.assertEqual(tuple(m["method"] for m in c["methods"]),NAMES)
            self.assertEqual(c["code"],24)
        self.assertEqual(len(FOCUS["suffixes"].split()),10)
        fake = []
        for k in FOCUS["suffixes"].split():
            a,b = k.split("/")
            self.assertIn(a,NAMES)
            self.assertIn(b,NAMES)
            for c in cases:
                fake.append(dict(case=c["case"],method=a,reference=b,speed1="1.2",speed2="1.3",
                                 result="faster",arena_B=30,reference_arena_B=12,left_B=1,reference_left_B=1))
        groups = setup_bands(fake,2,"suffixes")
        self.assertEqual(len(groups),60)
        self.assertTrue(all(r["n"]==30 and r["faster"]==30 for r in groups if r["band"]=="all"))
        with self.assertRaises(ValueError):
            bands("suffixes","unknown",0)

    def test_ties(self):
        plans = {(r["case"],r["method"]):r for r in read(ROOT/"plans.csv")}
        cases = {r["case"]:r for r in read(ROOT/"cases.csv")}
        for c in cases:
            a,b,d,e = (plans[c,k] for k in NAMES[6:])
            self.assertLessEqual(int(b["parts"]),int(a["parts"]))
            self.assertEqual(b["parts"],d["parts"])
            self.assertEqual(d["parts"],e["parts"])
            self.assertLessEqual(int(d["fee"]),int(e["fee"]))
            self.assertLessEqual(int(d["fee"]),int(b["fee"]))
        for m in LENGTHS:
            a,b = (f"suffixes-{p}-{m}" for p in ("local","plane"))
            self.assertEqual(cases[a]["answer"],cases[b]["answer"])
            self.assertNotEqual(cases[a]["inputs"],cases[b]["inputs"])
            self.assertEqual(plans[a,"live"]["widths"],"15 15")
            self.assertEqual(plans[b,"live"]["parts"],"4")
            self.assertEqual(plans[a,"edge8"]["parts"],"3")


if __name__=="__main__":
    unittest.main()
