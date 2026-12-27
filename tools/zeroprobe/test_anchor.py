"""Exercise both exact regimes, decline the first unhandled density."""
from collections import Counter
import unittest

from analyze import FOCUS
from build_probe import inventory,frame_layout
from effects import bands,setup_bands
from row_compact import read
from row_anchor_arm import GROUPS,NAMES,ROOT,SLACK,split


class AnchorBoard(unittest.TestCase):
    def test_roster(self):
        cases = inventory(offline=True,suite="anchor")
        self.assertEqual(frame_layout("anchor"),frame_layout("grid"))
        self.assertEqual(Counter(bands("anchor",r["case"],r["m"]) for r in cases),
                         dict(public=14,prior=16,grid=2,triples=2,mixed=2,tight=3,near=9,outside=3))
        self.assertEqual(len(FOCUS["anchor"].split()),9)
        fake = []
        for c in cases:
            self.assertEqual(c["code"],29)
            self.assertEqual(tuple(m["method"] for m in c["methods"]),NAMES)
            for pair in FOCUS["anchor"].split():
                a,b = pair.split("/")
                self.assertIn(a,NAMES)
                self.assertIn(b,NAMES)
                fake.append(dict(case=c["case"],method=a,reference=b,speed1="1.07",speed2="1.08",
                                 result="faster",arena_B=30,reference_arena_B=12,left_B=1,reference_left_B=1))
        self.assertEqual(len(setup_bands(fake,2,"anchor")),9*9)
        blocks = list(split({c["case"]:(None,c,None) for c in cases}))
        self.assertEqual(sum(map(len,blocks)),51)
        self.assertGreater(len(blocks),1)
        for block in blocks:
            self.assertLessEqual(sum(c["size"] for _,c,_ in block.values())+32,80<<20)

    def test_outcomes(self):
        pl = {(r["case"],r["method"]):r for r in read(ROOT/"plans.csv")}
        work = {(r["case"],r["method"]):r for r in read(ROOT/"arm/work.csv")}
        for g in GROUPS:
            for s in SLACK:
                m = g*(256-max(s,1))+(s==0)
                case = f"anchor-g{g}-s{s}-{m}"
                self.assertEqual(pl[case,"dense"]["status"],"majority" if s<=85 else "unknown")
                self.assertEqual(pl[case,"full"]["status"],"saturated" if s==0 else "unknown")
                self.assertEqual(work[case,"fixed8"]["groups"],"3")
                self.assertEqual(work[case,"dense"]["groups"],"2" if s<=85 else "3")
        for order in ("sorted","shuffled"):
            c = f"anchor-mixed-{order}-65388"
            self.assertEqual(pl[c,"dense"]["changed"],"1")
            self.assertEqual(pl[c,"dense"]["bits"],"1")
            self.assertEqual(pl[c,"fixed8"]["tail"],"384")
            self.assertEqual(pl[c,"full"]["tail"],"256")
            c = f"anchor-triples-{order}-6561"
            self.assertEqual(pl[c,"fixed8"]["tail"],"6561")
            self.assertEqual(pl[c,"dense"]["tail"],"256")
        with self.assertRaises(ValueError):
            bands("anchor","anchor-g256-s255-256",256)


if __name__=="__main__":
    unittest.main()
