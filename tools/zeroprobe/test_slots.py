"""Freeze allocation, product and grouping controls for instruction-order tests."""
from collections import Counter
import unittest

from analyze import FOCUS
from build_probe import checked_size,inventory
from effects import bands,setup_bands
from row_slots_arm import NAMES,band


class SlotsBoard(unittest.TestCase):
    def test_schedule(self):
        cases = inventory(offline=True,suite="slots")
        self.assertEqual(Counter(band(c["case"]) for c in cases),
                         dict(public=7,trap=7,suffix=3,width=7,short=7,long=7))
        self.assertEqual(len(FOCUS["slots"].split()),24)
        for c in cases:
            self.assertEqual(band(c["case"]),bands("slots",c["case"],c["m"]))
            self.assertEqual(tuple(m["method"] for m in c["methods"]),NAMES)
            self.assertEqual(c["code"],90)
            self.assertEqual(c["size"],checked_size(c["m"],128,"slots"))
            self.assertLess(max(m["allocated"] for m in c["methods"]),20<<20)
            tab = {m["method"]:m for m in c["methods"]}
            self.assertEqual(len(tab),16)
            for name in ("word","turn","wide"):
                source = tab[name+"-src"]
                for j,variant in enumerate(("sum","dag"),1):
                    candidate = tab[name+"-"+variant]
                    self.assertEqual(candidate["insns"],source["insns"]+j)
                    for k in ("left","work","allocated","reps"):
                        self.assertEqual(source[k],candidate[k])
            for k in ("left","work","allocated","reps","insns"):
                self.assertEqual(tab["word-dag"][k],tab["copydag"][k])
        with self.assertRaises(ValueError):
            bands("slots","slots-11-4096",4096)
        with self.assertRaises(ValueError):
            bands("slots","slots-10-257",258)
        fake = []
        for pair in FOCUS["slots"].split():
            a,b = pair.split("/")
            self.assertIn(a,NAMES)
            self.assertIn(b,NAMES)
            for c in cases:
                fake.append(dict(case=c["case"],method=a,reference=b,speed1="1.07",speed2="1.08",
                                 result="faster",arena_B=30,reference_arena_B=12,left_B=1,reference_left_B=1))
        rows = setup_bands(fake,2,"slots")
        self.assertEqual(len(rows),24*7)
        self.assertTrue(all(r["n"]==38 and r["faster"]==38 for r in rows if r["band"]=="all"))
