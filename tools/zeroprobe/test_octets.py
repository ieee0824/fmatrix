"""Check the fixed inventory and test the conversion crossover on synthetic batches."""
from collections import Counter
from itertools import product
import unittest

from analyze import FOCUS, SETUP_FAMILIES
from build_probe import event0, frame_layout, inventory
from effects import bands
from reuse import OCTET_TOTALS, report
from row_octets_arm import BANDS, NAMES, ROOT, read, verify
from schedule import header, PAIRS, PASSES


class Octets(unittest.TestCase):
    def test_inventory(self):
        cases = inventory(offline=True,suite="octets")
        self.assertEqual(frame_layout("octets"),frame_layout("hot"))
        self.assertEqual(event0("octets"),"dep")
        self.assertEqual(header("octets"),header("duo"))
        self.assertIn("octets",SETUP_FAMILIES)
        self.assertEqual(tuple(FOCUS["octets"].split()[5:]),OCTET_TOTALS)
        self.assertEqual(Counter(bands("octets",r["case"],r["m"]) for r in cases),BANDS)
        for c in cases:
            self.assertEqual(c["code"],35)
            self.assertEqual(tuple(m["method"] for m in c["methods"]),NAMES)
        with self.assertRaises(ValueError):
            bands("octets","a32-coverage-104",0)

    def test_pairing(self):
        jobs = {r["case"]:(None,r,{}) for r in read(ROOT/"cases.csv")}
        counts = {(r["case"],r["phase"],r["method"]):r for r in read(ROOT/"arm/counts.csv")}
        verify(jobs,counts)

    def test_totals(self):
        key = "corpus-sample"
        case = dict(case=key,family="octets",m=100)
        def series(flag=False,slow=False):
            run = {}
            for name,x,y in (("a",400,200),("b",2000,100)):
                if slow and name=="a":
                    y = 4000
                for i,j,k in product(range(1,PASSES+1),range(1,PAIRS+1),range(2)):
                    run[key,name,i,j,k] = dict(ns=1000*y,cycles=700*y,bad=False,
                                               setup_us=x,setup_cycles=700*x,setup_bad=name=="b" and flag)
            return run
        def check(*runs):
            data = report([case],runs,("a/b",),bands,free=("a/b",))
            self.assertEqual((len(data["totals"]),len(data["reuse"])),(9,18))
            return data["totals"]
        a = series()
        rows = check(a,a)
        self.assertEqual([r["result"] for r in rows],["faster"]*4+["held"]+["slower"]*4)
        self.assertEqual(float(rows[0]["speed1"]),3.5)
        self.assertEqual(float(rows[0]["cycles1"]),3.5)
        self.assertEqual(float(rows[4]["us1"]),3600)
        self.assertEqual(float(rows[4]["ref_us2"]),3600)
        self.assertEqual(float(rows[-1]["ref_us1"]),100)
        flags = check(a,series(flag=True))
        self.assertEqual(flags[0]["result"],"held")
        self.assertEqual(flags[-1]["result"],"slower")
        self.assertEqual(check(a,a,a,series(slow=True))[0]["result"],"held")
        # The median can favor one side even if an entire pass disagrees.
        flip = series()
        for k,r in flip.items():
            if k[1]=="a" and k[2]==1:
                r.update(ns=4000000,cycles=2800000)
        self.assertEqual(check(flip,flip)[0]["result"],"held")


if __name__=="__main__":
    unittest.main()
