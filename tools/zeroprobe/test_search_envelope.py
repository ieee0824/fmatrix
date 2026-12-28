"""Exercise the time envelope without connecting any board or taking timings."""
from fractions import Fraction
import unittest
from unittest.mock import patch

import search_envelope as env


class SearchEnvelope(unittest.TestCase):
    def test_outward(self):
        for n in range(1,89):
            a = Fraction(1000001,n)
            lo,hi = (env.outward(str(a),v) for v in (False,True))
            self.assertLessEqual(lo,a*10**6)
            self.assertLessEqual(a*10**6,hi)
            self.assertIn(hi-lo,(0,1))
        with self.assertRaises(ValueError):
            env.outward("-1",False)

    def test_shared(self):
        c = {("c",k):{"wall":(10,f),"cpu":(8,f-1)}
             for k,f in (("quick",20),("joined",29))}
        self.assertEqual(env.clocks(c,"c","quick","quick"),[(20,20),(19,19)])
        self.assertEqual(env.clocks(c,"c","joined","quick"),[(29,10),(28,8)])
        self.assertEqual(env.clocks(c,"c","",""),[(0,0),(0,0)])
        self.assertEqual(env.clocks(c,"c","quick",""),[(20,0),(19,0)])
        self.assertEqual(env.search("choose","sized"),"")
        self.assertEqual(env.search("sized","joined"),"quick")
        self.assertEqual(env.search("cross","ready"),"")
        with self.assertRaises(ValueError):
            env.search("unknown","ready")
        with patch.object(env,"EXTENDED",{"triple"}):
            self.assertEqual(env.search("triple","joined"),"joined")
            self.assertEqual(env.search("triple","combined"),"combined")
            self.assertEqual(env.scenarios("sized","triple"),("ready","joined","combined"))
            with self.assertRaises(ValueError):
                env.search("triple","quick")

    def test_intersections(self):
        self.assertEqual(env.joint((1,5),(5,None)),(5,5))
        self.assertIsNone(env.joint((1,4),(5,None)))
        for h in ([(0,0),(0,0)],[(40,40),(8,8)],[(36,11),(48,10)],[(7,8),(24,4)]):
            for a in ((1,2),(10,4),(2,11),(6,8)):
                for b in ((1,2),(10,4),(39,12),(82,7)):
                    for margin in (0,5):
                        row = {}
                        span = env.solve(row,a,b,h,margin)
                        for n in range(1,202):
                            both = all((100+margin)*(x+a[0]+n*a[1]) < 100*(y+b[0]+n*b[1]) for x,y in h)
                            self.assertEqual(env.contains(span,n),both)

    def test_same_input_and_complete_rosters(self):
        costs = env.host_costs()
        self.assertEqual(len(costs),252)
        for family,pairs in env.PAIRS.items():
            self.assertEqual(len(env.sources(family)),42)
            self.assertEqual(len(set(pairs)),len(pairs))
            times = [dict(case=r["case"],method=x["method"],setup_us1="2",setup_us2="3",
                          valid1="16",valid2="16",stable_ns1="1000",stable_ns2="1150")
                     for r in env.inventory(offline=True,suite=family) for x in r["methods"]]
            spans,summary = env.report(family,times,2,costs)
            self.assertEqual(len(spans),len(pairs)*42*3*2)
            self.assertTrue(all(x["never"]==x["n"] for x in summary if x["search"]=="ready"))
            for other in (times[1:],times+times[:1]):
                with self.assertRaises(ValueError):
                    env.report(family,other,2,costs)


if __name__=="__main__":
    unittest.main()
