"""Check capacity interventions, selection and board events without a device."""
from collections import Counter
import unittest

from analyze import FOCUS
from build_probe import event0, frame_layout, inventory
from effects import bands, compare, setup_bands
from row_compact import read
from row_tags_arm import NAMES, ROOT
from schedule import header


class TagsBoard(unittest.TestCase):
    def test_roster(self):
        cases = inventory(offline=True,suite="tags")
        self.assertEqual(frame_layout("tags"),frame_layout("grid"))
        self.assertEqual(Counter(bands("tags",r["case"],r["m"]) for r in cases),
                         {"public":14,"prior":8,"outside":3,"boundary":6,"flip":6})
        plans = {r["case"]:r for r in read(ROOT/"plans.csv")}
        self.assertEqual(len(FOCUS["tags"].split()),14)
        fake = []
        for c in cases:
            self.assertEqual(c["code"],31)
            self.assertEqual(tuple(m["method"] for m in c["methods"]),NAMES)
            sizes = {m["method"]:m["left"] for m in c["methods"]}
            goal = "tag-early" if plans[c["case"]]["hit"]=="1" else "live-early"
            self.assertEqual(sizes["select"],sizes[goal])
            for n in ("tag","live"):
                self.assertEqual(sizes[n+"-issue"],sizes[n])
                self.assertIn(sizes[n+"-early"]-sizes[n],range(4))
            for pair in FOCUS["tags"].split():
                a,b = pair.split("/")
                self.assertIn(a,NAMES)
                self.assertIn(b,NAMES)
                fake.append(dict(case=c["case"],method=a,reference=b,speed1="1.07",speed2="1.08",
                                 result="faster",arena_B=30,reference_arena_B=12,left_B=1,reference_left_B=1))
        self.assertEqual(len(setup_bands(fake,2,"tags")),14*6)
        with self.assertRaises(ValueError):
            bands("tags","tags-unknown",0)

    def test_pairs(self):
        rows = {r["case"]:r for r in read(ROOT/"cases.csv")}
        work = {(r["case"],r["method"]):r for r in read(ROOT/"arm/work.csv")}
        plans = {r["case"]:r for r in read(ROOT/"plans.csv")}
        for g in (64,256):
            for n in (8,32,64):
                a,b = (f"tags-g{g}-n{n}-{band}" for band in ("boundary","flip"))
                self.assertEqual(int(rows[b]["nnz"])-int(rows[a]["nnz"]),1)
                self.assertNotEqual(rows[a]["inputs"],rows[b]["inputs"])
                for i,c in enumerate((a,b)):
                    self.assertEqual(int(rows[c]["m"]),g*n)
                    self.assertEqual(int(plans[c]["lower"]),256+i)
                    self.assertEqual(int(plans[c]["upper"]),256+i)
                    self.assertEqual(int(plans[c]["tags"]),256)
                    self.assertEqual(int(work[c,"tag"]["groups"]),2+i)
                    self.assertEqual(int(work[c,"fixed8"]["groups"]),3)
                    self.assertEqual(int(work[c,"dense"]["groups"]),3)

    def test_events(self):
        self.assertEqual(event0("tags"),"dep")
        self.assertEqual(header("tags"),header("duo"))
        c = "tags-g64-n8-boundary"
        fixture = dict(m=512,left_B=100,work_B=32,setup_us1=2,setup_us2=3,reps=10,
                       miss1=8,miss2=7,dep1=20,dep2=20)
        times = {(c,m):dict(fixture) for m in NAMES}
        pairs = {}
        for label in FOCUS["tags"].split():
            a,b = label.split("/")
            pairs[c,a,b] = dict(result="faster",speed1="1.2",speed2="1.2",first_win1=1,first_win2=1)
        times[c,"tag"].update(dep1=18,dep2=18)
        row = compare("tags",times,pairs,2)["effects"][0]
        self.assertEqual(row["less_dep"],1)
        self.assertEqual(row["faster_less_dep"],1)
        self.assertEqual(row["less_miss"],0)


if __name__=="__main__":
    unittest.main()
