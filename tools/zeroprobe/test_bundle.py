"""Freeze allocation, product and grouping controls for dictionary bundle tests."""
from collections import Counter
import unittest

from analyze import FOCUS
from build_probe import checked_size,inventory
from effects import bands,setup_bands
from row_bundle_arm import NAMES,band


class BundleBoard(unittest.TestCase):
    def test_schedule(self):
        cases = inventory(offline=True,suite="bundle")
        self.assertEqual(Counter(band(c["case"]) for c in cases),
                         dict(public=14,sparse=3,edge=3,release=3,many=3,mixed=3,full=3))
        self.assertEqual(len(FOCUS["bundle"].split()),24)
        for c in cases:
            self.assertEqual(band(c["case"]),bands("bundle",c["case"],c["m"]))
            self.assertEqual(tuple(m["method"] for m in c["methods"]),NAMES)
            self.assertEqual(c["code"],92)
            self.assertEqual(c["size"],checked_size(c["m"],128,"bundle"))
            self.assertLess(max(m["allocated"] for m in c["methods"]),32<<20)
            tab = {m["method"]:m for m in c["methods"]}
            self.assertEqual(len(tab),20)
            if band(c["case"])=="full":
                self.assertEqual(len({tab[n]["left"] for n in NAMES[12:]}),1)
            for k in ("left","work","allocated","reps","insns"):
                self.assertEqual(tab["bundle"][k],tab["copybundle"][k])
        with self.assertRaises(ValueError):
            bands("bundle","bundle-11-4096",4096)
        with self.assertRaises(ValueError):
            bands("bundle","bundle-edge-513",514)
        with self.assertRaises(ValueError):
            checked_size(16385,128,"bundle")
        fake = []
        for pair in FOCUS["bundle"].split():
            a,b = pair.split("/")
            self.assertIn(a,NAMES)
            self.assertIn(b,NAMES)
            for c in cases:
                fake.append(dict(case=c["case"],method=a,reference=b,speed1="1.07",speed2="1.08",
                                 result="faster",arena_B=30,reference_arena_B=12,left_B=1,reference_left_B=1))
        rows = setup_bands(fake,2,"bundle")
        self.assertEqual(len(rows),24*8)
        self.assertTrue(all(r["n"]==32 and r["faster"]==32 for r in rows if r["band"]=="all"))
