"""Left-only prototype masks and scheduled RAM comparisons."""
from collections import Counter
from itertools import product
import unittest

from analyze import FOCUS
from build_probe import inventory
from effects import bands,setup_bands
from row_compact import read
from row_peel_arm import MODES,NAMES,ROOT,partition,prepare


class PeelBoard(unittest.TestCase):
    def test_coverage(self):
        cases = inventory(offline=True,suite="peel")
        self.assertEqual(Counter(bands("peel",r["case"],r["m"]) for r in cases),
                         dict(public=14,trap=7,reverse=3,local=3,plane=3))
        for c in cases:
            self.assertEqual(tuple(m["method"] for m in c["methods"]),NAMES)
            self.assertEqual(c["code"],26)
        fake = []
        self.assertEqual(len(FOCUS["peel"].split()),11)
        for pair in FOCUS["peel"].split():
            a,b = pair.split("/")
            self.assertIn(a,NAMES)
            self.assertIn(b,NAMES)
            for c in cases:
                fake.append(dict(case=c["case"],method=a,reference=b,speed1="1.07",speed2="1.08",
                                 result="faster",arena_B=30,reference_arena_B=12,left_B=1,reference_left_B=1))
        groups = setup_bands(fake,2,"peel")
        self.assertEqual(len(groups),11*6)
        self.assertTrue(all(r["n"]==30 and r["faster"]==30 for r in groups if r["band"]=="all"))

    def test_saved(self):
        records = {(r["case"],r["method"]):r for r in read(ROOT/"plans.csv")}
        self.assertEqual(len(records),120)
        for r in read(ROOT/"cases.csv"):
            for name in MODES:
                p,w = prepare(r,name,None,records)
                self.assertEqual({k:str(v) for k,v in p.items()},records[r["case"],name])
                self.assertEqual(p["parts"],w["groups"])
        self.assertEqual(int(records["corpus-mnist-2","peel0"]["n"]),577)

    def test_disjoint(self):
        pairs = [(x,y) for x,y in product(range(256),repeat=2) if not x&y]
        for last,want in ((lambda x,y:x+y,(3,2)),(lambda x,y:255-y,(2,3))):
            words = [x | y<<8 | last(x,y)<<16 for x,y in pairs]
            for name,n in zip(("prefix0","peel0"),want,strict=True):
                self.assertEqual(len(partition(words,name)[0]),n)
        self.assertEqual(partition([0,0],"peel0"),([1],[1],[1]))


if __name__=="__main__":
    unittest.main()
