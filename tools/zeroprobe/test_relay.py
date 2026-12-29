"""Freeze allocation, product and grouping controls for dictionary relay tests."""
from collections import Counter
import unittest

from analyze import FOCUS
from build_probe import checked_size,inventory
from effects import bands,setup_bands
from row_relay_arm import NAMES,band


class RelayBoard(unittest.TestCase):
    def test_schedule(self):
        cases = inventory(offline=True,suite="relay")
        self.assertEqual(Counter(band(c["case"]) for c in cases),
                         dict(public=14,single=3,joint=3,sparse=3,crowded=3,none=3))
        self.assertEqual(len(FOCUS["relay"].split()),24)
        for c in cases:
            self.assertEqual(band(c["case"]),bands("relay",c["case"],c["m"]))
            self.assertEqual(tuple(m["method"] for m in c["methods"]),NAMES)
            self.assertEqual(c["code"],91)
            self.assertEqual(c["size"],checked_size(c["m"],128,"relay"))
            self.assertLess(max(m["allocated"] for m in c["methods"]),32<<20)
            tab = {m["method"]:m for m in c["methods"]}
            self.assertEqual(len(tab),18)
            if band(c["case"])=="none":
                self.assertEqual(len({tab[n]["left"] for n in NAMES[11:]}),1)
            for k in ("left","work","allocated","reps","insns"):
                self.assertEqual(tab["profit"][k],tab["copyprofit"][k])
        with self.assertRaises(ValueError):
            bands("relay","relay-11-4096",4096)
        with self.assertRaises(ValueError):
            bands("relay","relay-single-512",513)
        with self.assertRaises(ValueError):
            checked_size(16385,128,"relay")
        fake = []
        for pair in FOCUS["relay"].split():
            a,b = pair.split("/")
            self.assertIn(a,NAMES)
            self.assertIn(b,NAMES)
            for c in cases:
                fake.append(dict(case=c["case"],method=a,reference=b,speed1="1.07",speed2="1.08",
                                 result="faster",arena_B=30,reference_arena_B=12,left_B=1,reference_left_B=1))
        rows = setup_bands(fake,2,"relay")
        self.assertEqual(len(rows),24*7)
        self.assertTrue(all(r["n"]==29 and r["faster"]==29 for r in rows if r["band"]=="all"))
