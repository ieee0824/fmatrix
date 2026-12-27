"""Public data split, active-byte controls and the cost of short/empty regions."""
from collections import Counter
import unittest

from analyze import FOCUS
from build_probe import inventory
from effects import bands
from row_compact import read
from row_corpus128_arm import ROOT, NAMES, ROSTER, ids


class Corpus128(unittest.TestCase):
    def test_public_roster(self):
        cases = inventory(offline=True,suite="corpus128")
        self.assertEqual(len(cases),14)
        self.assertEqual({x["case"] for x in cases},set(ROSTER))
        self.assertEqual(Counter(bands("corpus128",x["case"],x["m"]) for x in cases),
                         dict(uci=7,image=6,tail=1))
        self.assertEqual(NAMES[0],"dense")
        self.assertEqual(len(FOCUS["corpus128"].split()),18)
        for pair in FOCUS["corpus128"].split():
            for method in pair.split("/"):
                self.assertIn(method,NAMES)
        plans = {(r["case"],r["method"]):r for r in read(ROOT/"plans.csv")}
        data = {r["case"]:r for r in read(ROOT/"cases.csv")}
        groups = set()
        for x in cases:
            case = x["case"]
            rows = {r["method"]:r for r in x["methods"]}
            self.assertEqual(tuple(rows),NAMES)
            self.assertEqual(x["m"],ROSTER[case][1])
            keep = ids(data[case])
            n = len(keep)
            groups.add(n)
            self.assertEqual(int(plans[case,"active1"]["groups"]),n)
            if n==16:
                for origin,target in (("solo","active1"),("ops","active3")):
                    for k in ("left","work","insns"):
                        self.assertEqual(rows[origin][k],rows[target][k])
            for i in (1,2,3):
                p = plans[case,"active"+str(i)]
                atoms = [list(map(int,g.split("+"))) for g in p["parts"].split()]
                self.assertEqual(sorted(v for a in atoms for v in a),keep)
                self.assertTrue(all(1<=len(a)<=i for a in atoms))
                if i>1:
                    self.assertLessEqual(int(p["ops"]),int(plans[case,"active"+str(i-1)]["ops"]))
        self.assertIn(16,groups)
        self.assertLess(min(groups),16)
        self.assertLessEqual(len(ids(data["corpus-mnist-6"])),2)


if __name__=="__main__":
    unittest.main()
