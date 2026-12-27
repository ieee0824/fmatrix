"""Check thresholds, repair traffic and matched fallback controls without USB."""
from collections import Counter
import unittest

from analyze import FOCUS
from build_probe import event0, frame_layout, inventory
from effects import bands, setup_bands
from row_compact import read
from row_paths_arm import NAMES, ROOT
from schedule import header


class PathsBoard(unittest.TestCase):
    def test_cases(self):
        cases = inventory(offline=True,suite="paths")
        self.assertEqual(frame_layout("paths"),frame_layout("peel"))
        self.assertEqual(event0("paths"),"dep")
        self.assertEqual(header("paths"),header("duo"))
        self.assertEqual(len(FOCUS["paths"].split()),12)
        self.assertEqual(Counter(bands("paths",r["case"],r["m"]) for r in cases),
                         {"public":14,"boundary":6,"flip":6,"copies64":5,"copies256":5})
        samples = []
        for c in cases:
            self.assertEqual(c["code"],32)
            self.assertEqual(tuple(m["method"] for m in c["methods"]),NAMES)
            for pair in FOCUS["paths"].split():
                a,b = pair.split("/")
                self.assertIn(a,NAMES)
                self.assertIn(b,NAMES)
                samples.append(dict(case=c["case"],method=a,reference=b,speed1="1.2",speed2="1.3",
                                    result="faster",arena_B=30,reference_arena_B=12,left_B=1,reference_left_B=1))
        self.assertEqual(len(setup_bands(samples,2,"paths")),12*6)
        with self.assertRaises(ValueError):
            bands("paths","paths-g32-n32-q7",0)

    def test_traffic(self):
        data = {(r["case"],r["method"]):r for r in read(ROOT/"arm/counts.csv") if r["phase"]=="full"}
        self.assertEqual(len(data),360)
        for p in read(ROOT/"plans.csv"):
            c,n = p["case"],int(p["minimum"])
            if c.startswith("paths-"):
                q = int(c.split("-q")[-1])
                self.assertEqual(n,min(q,7))
                negative = q>7 or q==7 and int(p["g"])==256
                self.assertEqual(int(p["positive"]),0 if negative else n)
            for m in NAMES:
                r = data[c,m]
                limit = {"one-early":1,"seven":7,"seven-early":7,"safe":7}.get(m,0)
                added = 16*n if 0<n<=limit else 0
                self.assertEqual(int(r["dst_read_B"]),added)
                self.assertEqual(int(r["dst_write_B"]),added+16*int(r["m"]))
                self.assertEqual(int(r["allocated_B"]),0)
            ref = "seven-early" if 0<=n<=7 else "live-early"
            for key in ("left_B","work_B","insns","work_read_B","work_write_B"):
                self.assertEqual(data[c,"safe"][key],data[c,ref][key],(c,key,ref))


if __name__=="__main__":
    unittest.main()
