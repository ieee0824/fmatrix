"""Keep order controls and their adverse examples in both clocks."""
from collections import Counter
import unittest

from analyze import FOCUS
from build_probe import inventory
from effects import bands, setup_bands
from row_compact import read
from row_pairtrap_arm import NAMES, ROOT, PUBLIC, TRAP, REVERSE


class PairtrapBoard(unittest.TestCase):
    def test_coverage(self):
        cases = inventory(offline=True,suite="pairtrap")
        self.assertEqual([x["case"] for x in cases],list(PUBLIC+TRAP+REVERSE))
        self.assertEqual(Counter(bands("pairtrap",x["case"],x["m"]) for x in cases),
                         dict(wide=5,other=9,trap=7,reverse=3))
        for x in cases:
            self.assertEqual(tuple(m["method"] for m in x["methods"]),NAMES)
            self.assertEqual(x["code"],22)
        plans = {(r["case"],r["method"]):r for r in read(ROOT/"plans.csv")}
        for c in PUBLIC:
            self.assertEqual(bands("pairtrap",c,0)=="wide",
                             int(plans[c,"active3"]["fee"])>int(plans[c,"wide"]["fee"]))
        for c in TRAP:
            self.assertEqual(plans[c,"guard"]["parts"],"2")
        self.assertEqual(plans[TRAP[-1],"gain"]["parts"],"9")
        self.assertGreater(int(plans[REVERSE[-1],"guard"]["fee"]),int(plans[REVERSE[-1],"gain"]["fee"]))
        fake = []
        for pair in FOCUS["pairtrap"].split():
            a,b = pair.split("/")
            for name in (a,b):
                self.assertIn(name,NAMES)
            for x in cases:
                fake.append(dict(case=x["case"],method=a,reference=b,speed1="1.02",speed2="0.98",
                                 result="held",arena_B=15,reference_arena_B=12,left_B=1,reference_left_B=1))
        groups = setup_bands(fake,2,"pairtrap")
        self.assertEqual(len(groups),60)
        self.assertTrue(all(g["n"]==14 and g["held"]==14 for g in groups if g["band"]=="public"))


if __name__=="__main__":
    unittest.main()
