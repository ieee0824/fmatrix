"""Freeze allocation, product and grouping controls for nine-table gather tests."""
from collections import Counter
import unittest

from analyze import FOCUS
from build_probe import checked_size,inventory
from effects import bands,setup_bands
from row_nine_arm import NAMES,band


class NineBoard(unittest.TestCase):
    def test_schedule(self):
        cases = inventory(offline=True,suite="nine")
        self.assertEqual(Counter(band(c["case"]) for c in cases),
                         dict(public=3,fixed=7,full=7,added=3,mixed=3))
        self.assertEqual(len(FOCUS["nine"].split()),24)
        for c in cases:
            self.assertEqual(band(c["case"]),bands("nine",c["case"],c["m"]))
            self.assertEqual(tuple(m["method"] for m in c["methods"]),NAMES)
            self.assertEqual(c["code"],93)
            self.assertEqual(c["size"],checked_size(c["m"],128,"nine"))
            self.assertLess(max(m["allocated"] for m in c["methods"]),32<<20)
            tab = {m["method"]:m for m in c["methods"]}
            self.assertEqual(len(tab),20)
            self.assertEqual(tab["pipe"]["left"],tab["double"]["left"])
            self.assertEqual(tab["profit"]["left"],tab["zero"]["left"])
            self.assertEqual(tab["profit"]["work"],tab["pipe"]["work"])
            self.assertEqual(tab["seed"]["work"],tab["mirror"]["work"])
            for k in ("left","work","allocated","reps","insns"):
                self.assertEqual(tab["pipe"][k],tab["copypipe"][k])
        with self.assertRaises(ValueError):
            bands("nine","nine-11-4096",4096)
        with self.assertRaises(ValueError):
            bands("nine","nine-full-257",258)
        with self.assertRaises(ValueError):
            checked_size(16385,128,"nine")
        fake = []
        for pair in FOCUS["nine"].split():
            a,b = pair.split("/")
            self.assertIn(a,NAMES)
            self.assertIn(b,NAMES)
            for c in cases:
                fake.append(dict(case=c["case"],method=a,reference=b,speed1="1.07",speed2="1.08",
                                 result="faster",arena_B=30,reference_arena_B=12,left_B=1,reference_left_B=1))
        rows = setup_bands(fake,2,"nine")
        self.assertEqual(len(rows),24*6)
        self.assertTrue(all(r["n"]==23 and r["faster"]==23 for r in rows if r["band"]=="all"))
