"""Pin signed offsets, translation and packed ARM reader controls."""
from collections import Counter
import unittest

from analyze import FOCUS
from build_probe import checked_size,inventory
from effects import bands,setup_bands
from row_affine_arm import NAMES,SHAPES


class AffineBoard(unittest.TestCase):
    def test_schedule(self):
        cases = inventory(offline=True,suite="affine")
        counts = {s:4 if s in ("missing","limit","heavy") else 3 for s in SHAPES}
        self.assertEqual(Counter(bands("affine",r["case"],r["m"]) for r in cases),counts)
        self.assertEqual(len(FOCUS["affine"].split()),16)
        for c in cases:
            shape = bands("affine",c["case"],c["m"])
            self.assertEqual(tuple(m["method"] for m in c["methods"]),NAMES)
            self.assertEqual(c["code"],87)
            self.assertEqual(c["size"],checked_size(c["m"],128,"affine"))
            self.assertLess(max(m["allocated"] for m in c["methods"]),20<<20)
            tab = {m["method"]:m for m in c["methods"]}
            for k in ("left","work","insns"):
                for a,b in (("offset","stationary"),("translated","rapid"),("rapid","copyrapid"),
                            ("small","batched"),("word4","fast4"),("word-rot","rot8")):
                    self.assertEqual(tab[a][k],tab[b][k])
                if shape=="heavy":
                    self.assertEqual(tab["offset"][k],tab["small"][k])
            for k in ("left","work"):
                self.assertEqual(tab["small"][k],tab["peel16"][k])
                self.assertEqual(tab["translated"][k],tab["offset"][k])
            self.assertEqual(tab["rapid"]["allocated"],tab["copyrapid"]["allocated"])
            self.assertEqual(tab["offset"]["left"]<tab["small"]["left"],shape!="heavy")
            self.assertEqual(tab["near"]["left"]<tab["small"]["left"],shape in ("linear","one"))
        with self.assertRaises(ValueError):
            bands("affine","affine-other-1021",1021)
        fake = []
        for pair in FOCUS["affine"].split():
            a,b = pair.split("/")
            self.assertIn(a,NAMES)
            self.assertIn(b,NAMES)
            for c in cases:
                fake.append(dict(case=c["case"],method=a,reference=b,speed1="1.07",speed2="1.08",
                                 result="faster",arena_B=30,reference_arena_B=12,left_B=1,reference_left_B=1))
        rows = setup_bands(fake,2,"affine")
        self.assertEqual(len(rows),16*14)
        self.assertTrue(all(r["n"]==42 and r["faster"]==42 for r in rows if r["band"]=="all"))
