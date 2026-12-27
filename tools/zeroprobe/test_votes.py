"""Check the budget and sign controls of the interval-repair experiment."""
from collections import Counter
import unittest

from analyze import FOCUS
from build_probe import inventory
from effects import bands, setup_bands
from row_compact import read
from row_votes_arm import NAMES,ROOT,details,jobs_for


class VotesBoard(unittest.TestCase):
    def test_coverage(self):
        cases = inventory(offline=True,suite="votes")
        self.assertEqual(Counter(bands("votes",r["case"],r["m"]) for r in cases),
                         dict(public=14,trap=7,reverse=3,local=3,plane=3,after=6,before=6))
        for c in cases:
            self.assertEqual(tuple(m["method"] for m in c["methods"]),NAMES)
            self.assertEqual(c["code"],25)
        fake = []
        self.assertEqual(len(FOCUS["votes"].split()),14)
        for pair in FOCUS["votes"].split():
            a,b = pair.split("/")
            self.assertIn(a,NAMES)
            self.assertIn(b,NAMES)
            for c in cases:
                fake.append(dict(case=c["case"],method=a,reference=b,speed1="1.07",speed2="1.08",
                                 result="faster",arena_B=30,reference_arena_B=12,left_B=1,reference_left_B=1))
        groups = setup_bands(fake,2,"votes")
        self.assertEqual(len(groups),14*8)
        self.assertTrue(all(r["n"]==42 and r["faster"]==42 for r in groups if r["band"]=="all"))
        with self.assertRaises(ValueError):
            bands("votes","votes-unlisted-1-1021",1021)

    def test_projections(self):
        cases,plans,work = (read(ROOT/(n+".csv")) for n in ("cases","plans","arm/work"))
        jobs = jobs_for(cases,plans,work)
        self.assertEqual(len(jobs),42)
        for m in (1021,12289):
            for a in (1,8,32):
                key = f"-{a}-{m}"
                (_,x,p),(_,y,q) = (jobs["votes-"+k+key] for k in ("after","before"))
                self.assertEqual(x["answer"],y["answer"])
                self.assertNotEqual(x["inputs"],y["inputs"])
                if a==1 and m==12289:
                    for sched in (p,q):
                        self.assertEqual(sched["both4"]["groups"],10)
                        self.assertGreater(sched["both4"]["positive"],0)
                        self.assertGreater(sched["both4"]["negative"],0)
                        self.assertEqual(sched["price"]["groups"],15)
        with self.assertRaises(ValueError):
            details(dict(plans[0],fee=100))


if __name__=="__main__":
    unittest.main()
