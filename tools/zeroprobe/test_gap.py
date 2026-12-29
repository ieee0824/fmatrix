"""Freeze scratch layout and unchanged instruction controls."""
from collections import Counter
import unittest

from analyze import FOCUS
from build_probe import checked_size,inventory
from effects import bands,setup_bands
from row_gap_arm import NAMES,band


class GapBoard(unittest.TestCase):
    def test_schedule(self):
        cases = inventory(offline=True,suite="gap")
        self.assertEqual(Counter(band(c["case"]) for c in cases),
                         dict(public=3,fixed=7,full=7,added=3,mixed=3,clash=3,inverse=3,uniform=3,spread=3))
        self.assertEqual(len(FOCUS["gap"].split()),21)
        for c in cases:
            self.assertEqual(band(c["case"]),bands("gap",c["case"],c["m"]))
            self.assertEqual(tuple(m["method"] for m in c["methods"]),NAMES)
            self.assertEqual(c["code"],94)
            self.assertEqual(c["size"],checked_size(c["m"],128,"gap"))
            self.assertLess(max(m["allocated"] for m in c["methods"]),32<<20)
            tab = {m["method"]:m for m in c["methods"]}
            self.assertEqual(len(tab),16)
            for k in ("left","work"):
                self.assertEqual(len({tab[m][k] for m in ("pipe",*NAMES[9:])}),1)
            for k in ("reps","insns"):
                self.assertEqual(len({tab[m][k] for m in NAMES[9:]}),1)
            self.assertEqual(tab["auto"]["allocated"],tab["copyauto"]["allocated"])
        with self.assertRaises(ValueError):
            bands("gap","gap-inverse-123",123)
        with self.assertRaises(ValueError):
            bands("gap","gap-clash-1021",4096)
        with self.assertRaises(ValueError):
            bands("gap","nine-11-4096",4096)
        with self.assertRaises(ValueError):
            bands("gap","nine-full-257",258)
        with self.assertRaises(ValueError):
            checked_size(16385,128,"gap")
        fake = []
        for pair in FOCUS["gap"].split():
            a,b = pair.split("/")
            self.assertIn(a,NAMES)
            self.assertIn(b,NAMES)
            for c in cases:
                fake.append(dict(case=c["case"],method=a,reference=b,speed1="1.07",speed2="1.08",
                                 result="faster",arena_B=30,reference_arena_B=12,left_B=1,reference_left_B=1))
        rows = setup_bands(fake,2,"gap")
        self.assertEqual(len(rows),21*10)
        self.assertTrue(all(r["n"]==35 and r["faster"]==35 for r in rows if r["band"]=="all"))
