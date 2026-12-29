"""Setup, controls and predeclared buckets for panel setup."""
from collections import Counter
import unittest

from analyze import FOCUS
from build_probe import checked_size,inventory
from effects import bands,setup_bands
from row_panel32_arm import NAMES
from row_mend_arm import SHAPES


class Panel32Board(unittest.TestCase):
    def test_schedule(self):
        cases = inventory(offline=True,suite="panel32")
        counts = {s:4 if s in ("two","three") else 3 for s in SHAPES}
        self.assertEqual(Counter(bands("panel32",r["case"],r["m"]) for r in cases),counts)
        self.assertEqual(len(FOCUS["panel32"].split()),15)
        for c in cases:
            shape = bands("panel32",c["case"],c["m"])
            self.assertEqual(tuple(m["method"] for m in c["methods"]),NAMES)
            self.assertEqual(c["code"],83)
            self.assertEqual(c["size"],checked_size(c["m"],128,"panel32"))
            self.assertLess(max(m["allocated"] for m in c["methods"]),20<<20)
            tab = {m["method"]:m for m in c["methods"]}
            for k in ("left","work","insns"):
                for method in NAMES[5:10]:
                    self.assertEqual(tab["mend"][k],tab[method][k])
                self.assertEqual(tab["word-rot"][k],tab["rot8"][k])
                self.assertEqual(tab["word4"][k],tab["fast4"][k])
            for k in ("left","work"):
                self.assertEqual(tab["small"][k],tab["peel16"][k])
            self.assertEqual(tab["packed"]["allocated"],tab["copypacked"]["allocated"])
        with self.assertRaises(ValueError):
            bands("panel32","mend-other-1021",1021)
        fake = []
        for pair in FOCUS["panel32"].split():
            a,b = pair.split("/")
            self.assertIn(a,NAMES)
            self.assertIn(b,NAMES)
            for c in cases:
                fake.append(dict(case=c["case"],method=a,reference=b,speed1="1.07",speed2="1.08",
                                 result="faster",arena_B=30,reference_arena_B=12,left_B=1,reference_left_B=1))
        rows = setup_bands(fake,2,"panel32")
        self.assertEqual(len(rows),15*8)
        self.assertTrue(all(r["n"]==23 and r["faster"]==23 for r in rows if r["band"]=="all"))
