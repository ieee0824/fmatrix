"""Freeze frequency-based layout and unchanged instruction controls."""
from collections import Counter
import unittest

from analyze import FOCUS
from build_probe import checked_size,inventory
from effects import bands,setup_bands
from row_shade_arm import NAMES,band


class ShadeBoard(unittest.TestCase):
    def test_schedule(self):
        cases = inventory(offline=True,suite="shade")
        self.assertEqual(Counter(band(c["case"]) for c in cases),
                         dict(public=3,fixed=7,full=7,added=3,mixed=3,clash=3,inverse=3,uniform=3,spread=3,fashion=4,kmnist=4))
        self.assertEqual(len(FOCUS["shade"].split()),24)
        for c in cases:
            self.assertEqual(band(c["case"]),bands("shade",c["case"],c["m"]))
            self.assertEqual(tuple(m["method"] for m in c["methods"]),NAMES)
            self.assertEqual(c["code"],95)
            self.assertEqual(c["size"],checked_size(c["m"],128,"shade"))
            self.assertLess(max(m["allocated"] for m in c["methods"]),32<<20)
            tab = {m["method"]:m for m in c["methods"]}
            self.assertEqual(len(tab),16)
            for k in ("left","work"):
                self.assertEqual(len({tab[m][k] for m in NAMES[3:]}),1)
            for k in ("reps","insns"):
                self.assertEqual(len({tab[m][k] for m in NAMES[3:]}),1)
            self.assertEqual(tab["top2"]["allocated"],tab["copy2"]["allocated"])
        with self.assertRaises(ValueError):
            bands("shade","gap-inverse-123",123)
        with self.assertRaises(ValueError):
            bands("shade","gap-clash-1021",4096)
        with self.assertRaises(ValueError):
            bands("shade","nine-11-4096",4096)
        with self.assertRaises(ValueError):
            bands("shade","nine-full-257",258)
        with self.assertRaises(ValueError):
            checked_size(16385,128,"shade")
        with self.assertRaises(ValueError):
            bands("shade","shade-kmnist-5-2048",10000)
        with self.assertRaises(ValueError):
            bands("shade","shade-fashion-2-2048",2048)
        fake = []
        for pair in FOCUS["shade"].split():
            a,b = pair.split("/")
            self.assertIn(a,NAMES)
            self.assertIn(b,NAMES)
            for c in cases:
                fake.append(dict(case=c["case"],method=a,reference=b,speed1="1.07",speed2="1.08",
                                 result="faster",arena_B=30,reference_arena_B=12,left_B=1,reference_left_B=1))
        rows = setup_bands(fake,2,"shade")
        self.assertEqual(len(rows),24*12)
        self.assertTrue(all(r["n"]==43 and r["faster"]==43 for r in rows if r["band"]=="all"))
