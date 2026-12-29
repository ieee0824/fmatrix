"""Freeze allocation, product and grouping controls for byte refinements."""
from collections import Counter
import unittest

from analyze import FOCUS
from build_probe import checked_size,inventory
from effects import bands,setup_bands
from row_jump_arm import NAMES,band


class JumpBoard(unittest.TestCase):
    def test_schedule(self):
        cases = inventory(offline=True,suite="jump")
        self.assertEqual(Counter(band(c["case"]) for c in cases),
                         dict(public=14,trap=10,suffix=6,independent=13,dependent=23))
        self.assertEqual(len(FOCUS["jump"].split()),16)
        for c in cases:
            self.assertEqual(band(c["case"]),bands("jump",c["case"],c["m"]))
            self.assertEqual(tuple(m["method"] for m in c["methods"]),NAMES)
            self.assertEqual(c["code"],86)
            self.assertEqual(c["size"],checked_size(c["m"],128,"jump"))
            self.assertLess(max(m["allocated"] for m in c["methods"]),20<<20)
            tab = {m["method"]:m for m in c["methods"]}
            for k in ("left","work","insns"):
                for target in NAMES[8:]:
                    self.assertEqual(tab["small"][k],tab[target][k])
                self.assertEqual(tab["word-rot"][k],tab["rot8"][k])
                self.assertEqual(tab["word4"][k],tab["fast4"][k])
            for k in ("left","work"):
                self.assertEqual(tab["small"][k],tab["peel16"][k])
            self.assertEqual(tab["copyfused"]["allocated"],tab["fused"]["allocated"])
        with self.assertRaises(ValueError):
            bands("jump","splitvote-other-1021",1021)
        fake = []
        for pair in FOCUS["jump"].split():
            a,b = pair.split("/")
            self.assertIn(a,NAMES)
            self.assertIn(b,NAMES)
            for c in cases:
                fake.append(dict(case=c["case"],method=a,reference=b,speed1="1.07",speed2="1.08",
                                 result="faster",arena_B=30,reference_arena_B=12,left_B=1,reference_left_B=1))
        rows = setup_bands(fake,2,"jump")
        self.assertEqual(len(rows),16*6)
        self.assertTrue(all(r["n"]==66 and r["faster"]==66 for r in rows if r["band"]=="all"))
