"""Tests of the exclusion, order and repeated-run gates without any device."""
import unittest

from analyze import audit, decide, labels, paired, percentile95
from build_probe import inventory, NAMES, SUITES
from schedule import schedule


class ZeroAnalysis(unittest.TestCase):
    def setUp(self):
        self.v = {}
        for rnd in range(1,5):
            for pair in (1,2):
                for flip in (0,1):
                    for method,reps in (("a",3),("b",2)):
                        self.v["case",method,rnd,pair,flip] = dict(
                            product_us=3000, product_cycles=2100000, reps=reps,
                            product_flags=0, setup_flags=0, product_midr=0x410fb767,
                            product_cachetype=0x1d152152)

    def result(self, a="a", b="b"):
        self.clock = audit(1,self.v)
        return paired(self.v,"case",a,b)

    def test_per_call_and_symmetric_gate(self):
        self.assertEqual(self.result()["speed"],1.5)
        self.assertEqual(self.result()["decision"],"faster")
        self.assertEqual(self.result("b","a")["decision"],"slower")
        self.assertEqual(decide([1.05]),"held")
        self.assertEqual(decide([1/1.05]),"held")
        self.assertEqual(percentile95(range(1,127)),120)

    def test_bad_interval_excludes_the_four_observations(self):
        self.v["case","b",1,1,1]["product_flags"] = 0x100
        self.v["case","a",2,1,0]["product_cycles"] = 1800000
        r = self.result()
        self.assertEqual((self.clock["overflow"],self.clock["drift"]),(1,1))
        self.assertEqual((r["valid"],r["rounds"],r["decision"]),(6,4,"faster"))
        self.v["case","a",3,1,0].update(product_us=1999,product_cycles=1999*700)
        r = self.result()
        self.assertEqual((self.clock["short"],r["valid"],r["decision"]),(1,5,"held"))

    def test_complete_time_coverage_and_both_orders(self):
        for pair in (1,2):
            self.v["case","a",1,pair,0]["product_flags"] = 0x400
        r = self.result()
        self.assertEqual((r["valid"],r["rounds"],r["decision"]),(6,3,"held"))
        for (_,method,rnd,pair,flip),item in self.v.items():
            item["product_flags"] = 0
            if method=="a" and flip:
                item["reps"] = 1
            if method=="a" and not flip:
                item["reps"] = 8
        r = self.result()
        self.assertAlmostEqual(r["speed"],2**.5)
        self.assertEqual((r["submin"],r["decision"]),(.5,"held"))

    def test_guest_names_and_schedule(self):
        all_cases = [c for suite in SUITES for c in inventory(offline=True,suite=suite)]
        for family in NAMES:
            cases = [c for c in all_cases if c["family"]==family]
            n = len(cases[0]["methods"])
            self.assertEqual(len({frozenset((a,b)) for _,a,b in labels(cases)}),n*(n-1)//2)
            jobs = list(schedule(cases,1))
            self.assertEqual(len(jobs),16*n*len(cases))
            for i in range(0,len(jobs),2*n):
                left = jobs[i:i+n]
                right = jobs[i+n:i+2*n]
                for (p,c,m),(q,d,w) in zip(left,right[::-1]):
                    self.assertEqual((c,m,p[:5],p[6]+q[6]),(d,w,q[:5],n+1))
                    self.assertEqual((p[5],q[5]),(0,1))

    def test_rotated_planes(self):
        cases = inventory(suite="boundary",offline=True)
        self.assertEqual(len(cases),15)
        for c in cases:
            self.assertLess(c["m"]*4,65536)
            data = {m["method"]:m for m in c["methods"]}
            self.assertEqual(len(data),8)
            for name,m in data.items():
                self.assertTrue(4<=m["reps"]<=2048 and m["reps"]%4==0)
                if name.endswith("-turn"):
                    for k in ("left","work","allocated","reps","insns"):
                        self.assertEqual(m[k],data[name[:-5]][k])


if __name__ == "__main__":
    unittest.main()
