"""Freeze boundary and control comparisons and unchanged instruction controls."""
from collections import Counter
import unittest

from analyze import FOCUS
from build_probe import checked_size,inventory
from effects import bands,setup_bands
from row_ledge_arm import NAMES,band


class LedgeBoard(unittest.TestCase):
    def test_schedule(self):
        cases = inventory(offline=True,suite="ledge")
        self.assertEqual(Counter(band(c["case"]) for c in cases),
                         dict(mnist=11,fashion=11,kmnist=11,clash=6,inverse=6,uniform=6))
        self.assertEqual(len(FOCUS["ledge"].split()),32)
        for c in cases:
            self.assertEqual(band(c["case"]),bands("ledge",c["case"],c["m"]))
            self.assertEqual(tuple(m["method"] for m in c["methods"]),NAMES)
            self.assertEqual(c["code"],97)
            self.assertEqual(c["size"],checked_size(c["m"],128,"ledge"))
            self.assertLess(max(m["allocated"] for m in c["methods"]),32<<20)
            tab = {m["method"]:m for m in c["methods"]}
            self.assertEqual(len(tab),20)
            for k in ("left","work"):
                self.assertEqual(len({tab[m][k] for m in NAMES[6:]}),1)
            for k in ("reps","insns"):
                self.assertEqual(len({tab[m][k] for m in NAMES[6:]}),1)
            self.assertEqual(tab["top2"]["allocated"],tab["copy2"]["allocated"])
        with self.assertRaises(ValueError):
            bands("ledge","gap-inverse-123",123)
        with self.assertRaises(ValueError):
            bands("ledge","corpus-uci-tic",9580)
        with self.assertRaises(ValueError):
            bands("ledge","ledge-inverse-6",4095)
        with self.assertRaises(ValueError):
            bands("ledge","ledge-uniform-10",4096)
        with self.assertRaises(ValueError):
            checked_size(16385,128,"ledge")
        with self.assertRaises(ValueError):
            bands("ledge","ledge-kmnist-64",4096)
        with self.assertRaises(ValueError):
            bands("ledge","ledge-fashion-7",10000)
        fake = []
        for pair in FOCUS["ledge"].split():
            a,b = pair.split("/")
            self.assertIn(a,NAMES)
            self.assertIn(b,NAMES)
            for c in cases:
                fake.append(dict(case=c["case"],method=a,reference=b,speed1="1.07",speed2="1.08",
                                 result="faster",arena_B=30,reference_arena_B=12,left_B=1,reference_left_B=1))
        rows = setup_bands(fake,2,"ledge")
        self.assertEqual(len(rows),32*7)
        self.assertTrue(all(r["n"]==51 and r["faster"]==51 for r in rows if r["band"]=="all"))
