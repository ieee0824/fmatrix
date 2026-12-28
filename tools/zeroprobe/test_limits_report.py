"""Only left layout, table size and static kernel price may affect routing."""
from fractions import Fraction
import unittest

from limits_report import choose, eligible, pick, read, counters, evaluate, ROOT


class Limits(unittest.TestCase):
    def test_boundaries(self):
        names = ("high","table","left","equal","tie")
        plans = {n:dict(work_B=w,left_B=l,kernel=k) for n,w,l,k in
                 zip(names,(1500,2049,2048,2048,2048),(2,160,161,160,150),(20,5,8,10,10))}
        direct = eligible(names,plans,5,2048,32)
        self.assertEqual(direct,("high","equal","tie"))
        self.assertEqual(pick(direct,plans),"equal")
        self.assertEqual(pick(eligible(names,plans,5,2048,0),plans),"left")
        self.assertEqual(pick(eligible(names,plans,5,4096,32),plans),"table")
        self.assertEqual(pick(eligible(names,plans,5,1024,32),plans),"")
        self.assertEqual(choose("equal",direct,dict(high=Fraction(1),equal=Fraction(4),tie=Fraction(2))),
                         ("high",4))

    def test_moving_measurements(self):
        root = ROOT/"results/row-order/gray"
        panels,plans = [read(root/(s+".csv")) for s in ("cases","plans")]
        product,setup = counters(read(root/"arm/counts.csv"))["insns"]
        obs = {"base":(product,setup),"inverted":({k:1/v for k,v in product.items()},setup)}
        rows,summary = evaluate("gray",panels,plans,obs)
        n = 56*2*3*3
        self.assertEqual((len(rows),len(summary)),(2*n,2*2*3*3*3))
        empty = changes = 0
        for a,b in zip(rows[:n],rows[n:],strict=True):
            for k in ("case","cap_B","left_per_row","scope","method","candidates","kernel"):
                self.assertEqual(a[k],b[k])
            if not a["method"]:
                self.assertEqual((a["scope"],a["candidates"],a["optimal"],b["ratio"]),("old",0,"",""))
                empty += 1
            else:
                changes += a["first_best"]!=b["first_best"]
        self.assertGreater(empty,0)
        self.assertGreater(changes,0)


if __name__=="__main__":
    unittest.main()
