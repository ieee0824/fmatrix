"""Check exact ties, thresholds and competing oracle scopes before seeing Pi times."""
from fractions import Fraction
import unittest

from book_report import (SUPPORTED, ROOT, choose, counters, evaluate, main, matrix, pack_method,
                         read, score, timings, value)


class BookSelection(unittest.TestCase):
    def test_score(self):
        q = [Fraction(1),Fraction(21,20),Fraction(1050001,1000000)]
        self.assertEqual(score(q),dict(n=3,best=1,within=2,median_pct="5.000000",max_pct="5.000100"))
        with self.assertRaises(ValueError):
            score([Fraction(19,20)])
        for x in ("nan","inf","-1","0"):
            with self.assertRaises(ValueError):
                value(x)

    def test_tie(self):
        cost = {"a":value("7"),"b":value("7.0"),"c":value("1")}
        self.assertEqual(choose("b",("a","b"),cost),("a",1))
        self.assertEqual(choose("a",("a","b","c"),cost),("c",7))
        with self.assertRaises(ValueError):
            choose("a",("b","c"),cost)

    def test_pack_switch(self):
        a = dict(case="x",m=1021)
        p = dict(case="x",method="pdual2",updates=0,terms=42*1021)
        for up,n,k in ((0,0,"tdual2"),(0,1,"pdual2"),(1,1,"tdual2")):
            self.assertEqual(pack_method(a,dict(p,updates=up,terms=p["terms"]+n),"tdual2","pdual2"),k)

    def test_frozen(self):
        for name in SUPPORTED:
            main(name,True,True)
            root = ROOT/"results/row-order"/name
            a,b,c = [read(root/(k+".csv")) for k in ("cases","plans","selected")]
            ids = counters(read(root/"arm/counts.csv"))["insns"]
            rows = [dict(case=x,method=y,ns1=str(p),ns2="1.00",setup_us1=str(ids[1][x,y]),
                         setup_us2="10.00") for (x,y),p in ids[0].items()]
            runs = timings(rows,2)
            out = evaluate(a,b,c,runs)
            self.assertEqual(len(out["picks"]),24*len(a))
            self.assertEqual(len(out["pack_picks"]),8*len(a))
            for item in out["picks"]+out["pack_picks"]:
                if item["metric"]=="series2":
                    self.assertEqual(item["optimal"],1)
            with self.assertRaises(ValueError):
                timings(rows+rows[:1],2)
            with self.assertRaises(ValueError):
                evaluate(a,b,c,timings(rows[1:],2))
            c[0]["total"] = "0"
            with self.assertRaises(ValueError):
                matrix(a,b,c)


if __name__=="__main__":
    unittest.main()
