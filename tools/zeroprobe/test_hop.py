"""Isolate row-loop instruction differences from the one-time ARM dispatch."""
from collections import Counter
import unittest

from analyze import FOCUS
from build_probe import inventory
from effects import bands


class AddressDifferences(unittest.TestCase):
    def test_realized_variants(self):
        cases = inventory(offline=True,suite="hop")
        self.assertEqual(Counter(bands("hop",r["case"],r["m"]) for r in cases),
                         dict(prior=6,strips=12,linked=6,random=3))
        residuals = {}
        for case in cases:
            m = case["m"]
            seen = {v["method"]:v for v in case["methods"]}
            self.assertEqual(len(seen),20)
            for key in FOCUS["hop"].split():
                a,b = key.split("/")
                self.assertIn(a,seen)
                self.assertIn(b,seen)
            for width,n in ((4,32),(6,22),(7,19)):
                s = str(width)
                self.assertEqual({v["work"] for k,v in seen.items() if k.endswith(s)},
                                 {8*{4:512,6:1348,7:2308}[width]})
                for base,diff,saved in (("step","hop",n),("lead","pair",n),("pair","hop",1)):
                    x,y = seen[base+s],seen[diff+s]
                    self.assertEqual((x["left"],y["left"]),(m*n,m*n))
                    # Dispatch has a constant cost, independent of contents and m.
                    key = (base,diff,s)
                    d = x["insns"]-y["insns"]-saved*m
                    self.assertEqual(residuals.setdefault(key,d),d)
        self.assertEqual(len(residuals),9)


if __name__=="__main__":
    unittest.main()
