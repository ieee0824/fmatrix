"""Audit alignment, matched loops and event identities without a live device."""
from collections import Counter
from fractions import Fraction
import unittest

from analyze import FOCUS, individual
from build_probe import event0, frame_layout, inventory
from effects import bands, compare, miss_counts, setup_bands
from row_compact import read
from row_duo_arm import NAMES, ROOT
from row_duo_cost import regimes
from schedule import HEADER, header


class DuoBoard(unittest.TestCase):
    def test_roster(self):
        cases = inventory(offline=True,suite="duo")
        self.assertEqual(frame_layout("duo"),frame_layout("grid"))
        self.assertEqual(Counter(bands("duo",r["case"],r["m"]) for r in cases),
                         {"q28":12,"q38":12,"q136":12,"parity":12,"grid-general":5,"grid-parity":5})
        self.assertEqual(len(FOCUS["duo"].split()),22)
        fake = []
        for c in cases:
            self.assertEqual(c["code"],30)
            self.assertEqual(tuple(m["method"] for m in c["methods"]),NAMES)
            sizes = {m["method"]:m["left"] for m in c["methods"]}
            for n in ("2","4"):
                self.assertEqual(sizes["serial"+n],sizes["issue"+n])
                self.assertEqual(sizes["word"+n],sizes["early"+n])
                self.assertEqual(sizes["word"+n],sizes["pad"+n])
                self.assertIn(sizes["pad"+n]-sizes["issue"+n],range(4))
            for pair in FOCUS["duo"].split():
                a,b = pair.split("/")
                self.assertIn(a,NAMES)
                self.assertIn(b,NAMES)
                fake.append(dict(case=c["case"],method=a,reference=b,speed1="1.07",speed2="1.08",
                                 result="faster",arena_B=30,reference_arena_B=12,left_B=1,reference_left_B=1))
        self.assertEqual(len(setup_bands(fake,2,"duo")),22*7)

    def test_matched(self):
        loops = {r["method"]:r for r in read(ROOT/"arm/loops.csv")}
        for pair in FOCUS["duo"].split()[:4]:
            a,b = (loops[m] for m in pair.split("/"))
            self.assertNotEqual(a["ordered"],b["ordered"])
            for k in ("memory","multiset","instructions","rows","memory_ops"):
                self.assertEqual(a[k],b[k])
        for r in regimes():
            self.assertLessEqual(r["preceding"],0)
            self.assertGreater(r["at"],0)
            self.assertGreaterEqual(r["next"]-r["at"],8)

    def test_events(self):
        self.assertEqual(header("anchor"),HEADER)
        self.assertEqual(event0("anchor"),"access")
        self.assertEqual(event0("duo"),"dep")
        self.assertIn("product_dep",header("duo"))
        self.assertIn("setup_dep",header("duo"))
        self.assertNotIn("product_access",header("duo"))
        self.assertIn("product_miss",header("duo"))
        s = dict(ns=100,cycles=70,bad=False,product_miss=10,product_dep=14,reps=2,
                 setup_flags=0,setup_us=50)
        v = {("c","m",i,j,o):s for i in range(1,5) for j in (1,2) for o in (0,1)}
        row = individual(v,"c",{"method":"m"},"dep")
        self.assertEqual(row["dep"],7)
        self.assertNotIn("access",row)
        self.assertEqual(row["miss"],5)
        self.assertEqual(miss_counts({"reps":2048,"dep1":"0.000244"},1,"dep"),[Fraction(1,4096)])

    def test_strict_both(self):
        c = "margin-q28-768"
        fixture = dict(m=768,left_B=100,work_B=32,setup_us1=2,setup_us2=3,reps=10,
                       miss1=8,miss2=7,dep1=20,dep2=20)
        times = {(c,m):dict(fixture) for m in NAMES}
        pairs = {}
        for label in FOCUS["duo"].split():
            a,b = label.split("/")
            pairs[c,a,b] = dict(result="faster",speed1="1.2",speed2="1.2",first_win1=1,first_win2=1)
        for second,expect in [(19,0),(18.95,1)]:
            times[c,"issue2"].update(dep1=18,dep2=second)
            row = compare("duo",times,pairs,2)["effects"][0]
            self.assertEqual(row["less_dep"],expect)
            self.assertEqual(row["faster_less_dep"],expect)
            self.assertEqual(row["less_miss"],0)


if __name__=="__main__":
    unittest.main()
