"""Check the sparse signed schedule and distinguish equal work from equal capacity."""
from collections import Counter
from itertools import permutations
import unittest

from analyze import FOCUS
from build_probe import inventory
from effects import bands
from row_compact import read
from row_hinge_arm import ROOT,optimum


class SharedZero(unittest.TestCase):
    def test_gap_solver(self):
        for q in ((0,0,0,0),(0,255,2,255,1,3),(255,)*6,(17,2,7,1,19,5,7,4)):
            def price(x):
                step = max(x[i]+1+x[i+1] for i in range(1,len(x)-1,2))
                return x[0]+1+x[-1]+step*(len(x)//2-1),step
            self.assertEqual(optimum(q)[:2],min(map(price,permutations(q))))

    def test_observed(self):
        cases = inventory(offline=True,suite="hinge")
        self.assertEqual(Counter(bands("hinge",x["case"],x["m"]) for x in cases),
                         dict(prior=6,strips=12,linked=6,random=3,twins=12))
        plans = {(x["case"],x["method"]):x for x in read(ROOT/"plans.csv")}
        groups = set()
        for x in cases:
            name = x["case"]
            rows = {r["method"]:r for r in x["methods"]}
            for label in FOCUS["hinge"].split():
                for method in label.split("/"):
                    self.assertIn(method,rows)
            for field in ("work_read_B","work_write_B","keys","groups","left_B"):
                self.assertEqual(len({plans[name,k][field] for k in ("room","fixed","fit","byte")}),1)
            self.assertLessEqual(rows["fit"]["work"],rows["fixed"]["work"])
            self.assertLessEqual(rows["fixed"]["work"],rows["room"]["work"])
            self.assertEqual(rows["fit"]["work"],rows["byte"]["work"])
            n = int(plans[name,"join"]["groups"])
            groups.add(n)
            if n==16:
                for k in ("left","work","insns"):
                    self.assertEqual(rows["fit"][k],rows["join"][k])
        self.assertEqual(groups,{8,16})


if __name__=="__main__":
    unittest.main()
