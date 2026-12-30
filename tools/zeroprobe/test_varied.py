"""Freeze compact image and tabular comparisons and unchanged instruction controls."""
from collections import Counter
import unittest

from analyze import FOCUS
from build_probe import checked_size,inventory
from effects import bands,setup_bands
from row_varied_arm import NAMES,band


class VariedBoard(unittest.TestCase):
    def test_schedule(self):
        cases = inventory(offline=True,suite="varied")
        self.assertEqual(Counter(band(c["case"]) for c in cases),
                         dict(uci=7,mnist=7,fashion=7,kmnist=7))
        self.assertEqual(len(FOCUS["varied"].split()),32)
        for c in cases:
            self.assertEqual(band(c["case"]),bands("varied",c["case"],c["m"]))
            self.assertEqual(tuple(m["method"] for m in c["methods"]),NAMES)
            self.assertEqual(c["code"],96)
            self.assertEqual(c["size"],checked_size(c["m"],128,"varied"))
            self.assertLess(max(m["allocated"] for m in c["methods"]),32<<20)
            tab = {m["method"]:m for m in c["methods"]}
            self.assertEqual(len(tab),19)
            for k in ("left","work"):
                self.assertEqual(len({tab[m][k] for m in NAMES[6:]}),1)
            for k in ("reps","insns"):
                self.assertEqual(len({tab[m][k] for m in NAMES[6:]}),1)
            self.assertEqual(tab["top2"]["allocated"],tab["copy2"]["allocated"])
        with self.assertRaises(ValueError):
            bands("varied","gap-inverse-123",123)
        with self.assertRaises(ValueError):
            bands("varied","corpus-uci-tic",9580)
        with self.assertRaises(ValueError):
            bands("varied","nine-11-4096",4096)
        with self.assertRaises(ValueError):
            bands("varied","nine-full-257",258)
        with self.assertRaises(ValueError):
            checked_size(16385,128,"varied")
        with self.assertRaises(ValueError):
            bands("varied","varied-kmnist-5",4096)
        with self.assertRaises(ValueError):
            bands("varied","varied-fashion-7",10000)
        fake = []
        for pair in FOCUS["varied"].split():
            a,b = pair.split("/")
            self.assertIn(a,NAMES)
            self.assertIn(b,NAMES)
            for c in cases:
                fake.append(dict(case=c["case"],method=a,reference=b,speed1="1.07",speed2="1.08",
                                 result="faster",arena_B=30,reference_arena_B=12,left_B=1,reference_left_B=1))
        rows = setup_bands(fake,2,"varied")
        self.assertEqual(len(rows),32*5)
        self.assertTrue(all(r["n"]==28 and r["faster"]==28 for r in rows if r["band"]=="all"))
