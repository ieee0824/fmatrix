"""Blind Walsh decoding on exactly the frozen two-grid inputs."""
from collections import Counter
import unittest

from analyze import FOCUS
from build_probe import checked_size,inventory
from effects import bands,setup_bands
from row_compact import read
from row_found_arm import NAMES,ROOT,columns,grid


class FoundBoard(unittest.TestCase):
    def test_schedule(self):
        cases = inventory(offline=True,suite="found")
        self.assertEqual(Counter(bands("found",r["case"],r["m"]) for r in cases),dict(general=5,parity=5))
        self.assertEqual(read(ROOT/"cases.csv"),read(grid.ROOT/"cases.csv"))
        self.assertEqual(len(FOCUS["found"].split()),11)
        for c in cases:
            self.assertEqual(tuple(m["method"] for m in c["methods"]),NAMES)
            self.assertEqual(c["code"],81)
            self.assertEqual(c["size"],checked_size(c["m"],128,"found"))
            self.assertLess(max(m["allocated"] for m in c["methods"]),20<<20)
            tab = {m["method"]:m for m in c["methods"]}
            for k in ("left","work","insns"):
                self.assertEqual(tab["found"][k],tab["copyfound"][k])
                self.assertEqual(tab["matched"][k],tab["peel16"][k])
            self.assertEqual(tab["found"]["work"],4096)
            self.assertLess(tab["found"]["left"],tab["matched"]["left"])
        fake = []
        for pair in FOCUS["found"].split():
            a,b = pair.split("/")
            self.assertIn(a,NAMES)
            self.assertIn(b,NAMES)
            for c in cases:
                fake.append(dict(case=c["case"],method=a,reference=b,speed1="1.07",speed2="1.08",
                                 result="faster",arena_B=30,reference_arena_B=12,left_B=1,reference_left_B=1))
        rows = setup_bands(fake,2,"found")
        self.assertEqual(len(rows),11*3)
        self.assertTrue(all(r["n"]==10 and r["faster"]==10 for r in rows if r["band"]=="all"))

    def test_degenerate(self):
        self.assertEqual(columns([1<<(j//2) for j in range(256)]),(0,0,255,256))
        for rank in range(9):
            self.assertEqual(columns([j&((1<<rank)-1) for j in range(256)]),
                             (rank,rank,256-(1<<rank),0))
