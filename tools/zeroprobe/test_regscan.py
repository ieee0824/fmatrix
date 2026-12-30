"""Freeze allocation, product and grouping controls for ARMv6 table readers."""
from collections import Counter
import unittest

from analyze import FOCUS
from build_probe import checked_size,inventory
from effects import bands,setup_bands
from row_regscan_arm import NAMES,band


class RegscanBoard(unittest.TestCase):
    def test_schedule(self):
        cases = inventory(offline=True,suite="regscan")
        self.assertEqual(Counter(band(c["case"]) for c in cases),
                         dict(public=14,trap=10,suffix=6,width=16))
        self.assertEqual(len(FOCUS["regscan"].split()),28)
        for c in cases:
            self.assertEqual(band(c["case"]),bands("regscan",c["case"],c["m"]))
            self.assertEqual(tuple(m["method"] for m in c["methods"]),NAMES)
            self.assertEqual(c["code"],89)
            self.assertEqual(c["size"],checked_size(c["m"],128,"regscan"))
            self.assertLess(max(m["allocated"] for m in c["methods"]),20<<20)
            tab = {m["method"]:m for m in c["methods"]}
            for k in ("left","work","insns"):
                self.assertEqual(tab["turn"][k],tab["copyturn"][k])
                self.assertEqual(tab["word-rot"][k],tab["rot8"][k])
                self.assertEqual(tab["word4"][k],tab["fast4"][k])
            for name in NAMES[10:]:
                self.assertEqual(tab["track"]["work"],tab[name]["work"])
            for name in ("prefix16","original","bytes"):
                self.assertEqual(tab["track"]["left"],tab[name]["left"])
            pad = tab["pad"]["left"]-tab["bytes"]["left"]
            self.assertIn(pad,range(4))
            for name in ("word","turn","copyturn"):
                self.assertEqual(tab[name]["left"],tab["pad"]["left"])
            wide = c["case"] in ("regscan-10","corpus-mnist-2","corpus-mnist-3","corpus-mnist-4")
            self.assertEqual(tab["wide"]["left"]-tab["turn"]["left"],2*c["m"] if wide else 0)
            self.assertEqual(tab["copyturn"]["allocated"],tab["turn"]["allocated"])
        with self.assertRaises(ValueError):
            bands("regscan","regscan-17",1021)
        fake = []
        for pair in FOCUS["regscan"].split():
            a,b = pair.split("/")
            self.assertIn(a,NAMES)
            self.assertIn(b,NAMES)
            for c in cases:
                fake.append(dict(case=c["case"],method=a,reference=b,speed1="1.07",speed2="1.08",
                                 result="faster",arena_B=30,reference_arena_B=12,left_B=1,reference_left_B=1))
        rows = setup_bands(fake,2,"regscan")
        self.assertEqual(len(rows),28*5)
        self.assertTrue(all(r["n"]==46 and r["faster"]==46 for r in rows if r["band"]=="all"))
