"""Setup, controls and predeclared buckets for column selection."""
from collections import Counter
import unittest

from analyze import FOCUS
from build_probe import checked_size,inventory
from effects import bands,setup_bands
from row_splitvote_arm import NAMES,SHAPES


class SplitVoteBoard(unittest.TestCase):
    def test_schedule(self):
        cases = inventory(offline=True,suite="splitvote")
        counts = {s:4 if s in ("missing","mixed","heavy") else 3 for s in SHAPES}
        self.assertEqual(Counter(bands("splitvote",r["case"],r["m"]) for r in cases),counts)
        self.assertEqual(len(FOCUS["splitvote"].split()),15)
        for c in cases:
            shape = bands("splitvote",c["case"],c["m"])
            self.assertEqual(tuple(m["method"] for m in c["methods"]),NAMES)
            self.assertEqual(c["code"],85)
            self.assertEqual(c["size"],checked_size(c["m"],128,"splitvote"))
            self.assertLess(max(m["allocated"] for m in c["methods"]),20<<20)
            tab = {m["method"]:m for m in c["methods"]}
            for k in ("left","work","insns"):
                self.assertEqual(tab["near"][k],tab["copynear"][k])
                self.assertEqual(tab["near"][k],tab["learn"][k])
                self.assertEqual(tab["near"][k],tab["window"][k])
                if shape=="heavy":
                    self.assertEqual(tab["near"][k],tab["packed"][k])
                self.assertEqual(tab["word-rot"][k],tab["rot8"][k])
                self.assertEqual(tab["word4"][k],tab["fast4"][k])
            for k in ("left","work"):
                self.assertEqual(tab["small"][k],tab["peel16"][k])
            self.assertEqual(tab["near"]["allocated"],tab["copynear"]["allocated"])
            self.assertEqual(tab["near"]["left"]<tab["small"]["left"],shape!="heavy")
            self.assertEqual(tab["packed"]["left"]<tab["small"]["left"],shape in ("clean","repeat","burst"))
            self.assertEqual(tab["vote73"]["left"]<tab["small"]["left"],shape in ("clean","all4","burst"))
        with self.assertRaises(ValueError):
            bands("splitvote","splitvote-other-1021",1021)
        fake = []
        for pair in FOCUS["splitvote"].split():
            a,b = pair.split("/")
            self.assertIn(a,NAMES)
            self.assertIn(b,NAMES)
            for c in cases:
                fake.append(dict(case=c["case"],method=a,reference=b,speed1="1.07",speed2="1.08",
                                 result="faster",arena_B=30,reference_arena_B=12,left_B=1,reference_left_B=1))
        rows = setup_bands(fake,2,"splitvote")
        self.assertEqual(len(rows),15*12)
        self.assertTrue(all(r["n"]==36 and r["faster"]==36 for r in rows if r["band"]=="all"))
