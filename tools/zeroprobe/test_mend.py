"""Setup, controls and predeclared buckets for signed Walsh corrections."""
from collections import Counter
import unittest

from analyze import FOCUS
from build_probe import checked_size,inventory
from effects import bands,setup_bands
from row_mend_arm import NAMES,SHAPES


class MendBoard(unittest.TestCase):
    def test_schedule(self):
        cases = inventory(offline=True,suite="mend")
        counts = {s:4 if s in ("two","three") else 3 for s in SHAPES}
        self.assertEqual(Counter(bands("mend",r["case"],r["m"]) for r in cases),counts)
        self.assertEqual(len(FOCUS["mend"].split()),10)
        for c in cases:
            shape = bands("mend",c["case"],c["m"])
            self.assertEqual(tuple(m["method"] for m in c["methods"]),NAMES)
            self.assertEqual(c["code"],82)
            self.assertEqual(c["size"],checked_size(c["m"],128,"mend"))
            self.assertLess(max(m["allocated"] for m in c["methods"]),20<<20)
            tab = {m["method"]:m for m in c["methods"]}
            for k in ("left","work","insns"):
                self.assertEqual(tab["mend"][k],tab["copymend"][k])
            for k in ("left","work"):
                self.assertEqual(tab["mend"][k],tab["scalar"][k])
                if shape in ("early","three"):
                    self.assertEqual(tab["mend"][k],tab["peel16"][k])
            if shape not in ("early","three"):
                self.assertEqual(tab["mend"]["work"],4096)
                self.assertLess(tab["mend"]["left"],tab["peel16"]["left"])
        with self.assertRaises(ValueError):
            bands("mend","mend-other-1021",1021)
        fake = []
        for pair in FOCUS["mend"].split():
            a,b = pair.split("/")
            self.assertIn(a,NAMES)
            self.assertIn(b,NAMES)
            for c in cases:
                fake.append(dict(case=c["case"],method=a,reference=b,speed1="1.07",speed2="1.08",
                                 result="faster",arena_B=30,reference_arena_B=12,left_B=1,reference_left_B=1))
        rows = setup_bands(fake,2,"mend")
        self.assertEqual(len(rows),10*8)
        self.assertTrue(all(r["n"]==23 and r["faster"]==23 for r in rows if r["band"]=="all"))
