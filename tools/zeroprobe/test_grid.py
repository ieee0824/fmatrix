"""Two binary constructions, large frames and the known-group controls."""
from collections import Counter
import unittest

from analyze import FOCUS
from build_probe import checked_size,inventory
from effects import bands,setup_bands
from row_compact import read
from row_grid_arm import FULL,NAMES,ROOT,coordinates,coordinates_used


class GridBoard(unittest.TestCase):
    def test_schedule(self):
        cases = inventory(offline=True,suite="grid")
        self.assertEqual(Counter(bands("grid",r["case"],r["m"]) for r in cases),dict(general=5,parity=5))
        self.assertEqual(len(FOCUS["grid"].split()),13)
        for c in cases:
            self.assertEqual(tuple(m["method"] for m in c["methods"]),NAMES)
            self.assertEqual(c["code"],27)
            self.assertEqual(c["size"],checked_size(c["m"],128,"grid"))
            self.assertLess(max(m["allocated"] for m in c["methods"]),20<<20)
        fake = []
        for pair in FOCUS["grid"].split():
            a,b = pair.split("/")
            self.assertIn(a,NAMES)
            self.assertIn(b,NAMES)
            for c in cases:
                fake.append(dict(case=c["case"],method=a,reference=b,speed1="1.07",speed2="1.08",
                                 result="faster",arena_B=30,reference_arena_B=12,left_B=1,reference_left_B=1))
        rows = setup_bands(fake,2,"grid")
        self.assertEqual(len(rows),13*3)
        self.assertTrue(all(r["n"]==10 and r["faster"]==10 for r in rows if r["band"]=="all"))

    def test_extrema(self):
        known = {"general":[256,256,68,68],"parity":[128,256,129,256]}
        work = {(r["case"],r["method"]):r for r in read(ROOT/"arm/work.csv")}
        for shape,n in FULL.items():
            axes,masks = coordinates(shape)
            pairs = coordinates_used(axes,shape)
            self.assertEqual(len(pairs),n)
            words = [axes[0][x] | axes[1][y] for x,y in pairs]
            self.assertEqual([len({w&g for w in words}) for g in masks],known[shape])
            for order in ("sorted","shuffled"):
                key = f"grid-{shape}-{order}-{n}"
                self.assertEqual(work[key,"peel16"]["groups"],"2")
                self.assertEqual(work[key,"known2"]["groups"],"2")
                self.assertEqual(work[key,"raw4"]["groups"],"4")
                self.assertEqual(int(work[key,"walsh2"]["left_B"]),2*n+1)
                self.assertEqual(int(work[key,"walsh2"]["work_B"]),4096)
                self.assertEqual(work[key,"peel16"]["left_B"],work[key,"known2"]["left_B"])
        with self.assertRaises(ValueError):
            bands("grid","grid-invalid-12",12)


if __name__=="__main__":
    unittest.main()
