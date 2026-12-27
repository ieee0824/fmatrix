"""Full-key layout controls and predeclared split vs kept groups."""
from collections import Counter
import unittest

from analyze import FOCUS
from build_probe import inventory
from effects import bands
from row_compact import read
from row_bases_arm import ROOT,NAMES


class FullKeys(unittest.TestCase):
    def test_groups(self):
        cases = inventory(offline=True,suite="bases")
        self.assertEqual(Counter(bands("bases",x["case"],x["m"]) for x in cases),
                         dict(prior=12,split=9,kept=9))
        plans = {(x["case"],x["method"]):x for x in read(ROOT/"plans.csv")}
        self.assertEqual(len(FOCUS["bases"].split()),10)
        for x in cases:
            name = x["case"]
            self.assertEqual(x["code"],23)
            rows = {r["method"]:r for r in x["methods"]}
            self.assertEqual(tuple(rows),NAMES)
            for label in FOCUS["bases"].split():
                for method in label.split("/"):
                    self.assertIn(method,rows)
            self.assertEqual(plans[name,"join"]["groups"]=="16",
                             bands("bases",name,x["m"])=="split")
            self.assertEqual(rows["apart"]["work"]-rows["offset"]["work"],3*8)
            self.assertEqual(rows["lane256"]["work"],512+8*8*256)
            self.assertLessEqual(rows["lanefit"]["work"],rows["lane256"]["work"])
            self.assertEqual(len({rows[k]["left"] for k in NAMES[3:]}),1)
            for key in ("work_read_B","work_write_B"):
                self.assertEqual(len({plans[name,k][key] for k in ("apart","lane256","lanefit")}),1)
            self.assertEqual(int(plans[name,"offset"]["work_read_B"])-
                             int(plans[name,"apart"]["work_read_B"]),8*(6*4+7*16))
        with self.assertRaises(ValueError):
            bands("bases","bases-other-509",509)


if __name__=="__main__":
    unittest.main()
