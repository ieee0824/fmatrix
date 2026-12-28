"""Certify lookup word lengths, branch costs and the immutable input frame."""
from collections import Counter
import unittest

from analyze import FOCUS, SETUP_FAMILIES
from build_probe import INTEGRATED, RECIPE_FAMILIES, checked_size, event0, frame_layout, inventory
from effects import bands
from reuse import QUADS_TOTALS
from row_quads_arm import NAMES, ROOT, arbor, jobs_for, read, verify, variable
from schedule import header


class QuadsBoard(unittest.TestCase):
    def test_registered_cases(self):
        rows = inventory(offline=True,suite="quads")
        self.assertEqual(frame_layout("quads"),frame_layout("arbor"))
        self.assertEqual(event0("quads"),"dep")
        self.assertEqual(header("quads"),header("duo"))
        self.assertIn("quads",SETUP_FAMILIES)
        self.assertIn("quads",RECIPE_FAMILIES)
        self.assertNotIn("quads",INTEGRATED)
        fixed = FOCUS["quads"].split()
        self.assertEqual(len(set(fixed)),14)
        self.assertEqual(len(set(QUADS_TOTALS)),9)
        self.assertTrue(set(QUADS_TOTALS)<=set(fixed))
        for pair in fixed:
            self.assertTrue(set(pair.split("/"))<=set(NAMES))
        self.assertEqual(Counter(bands("quads",r["case"],r["m"]) for r in rows),arbor.host.BANDS)
        for r in rows:
            self.assertEqual(r["code"],45)
            self.assertEqual(tuple(m["method"] for m in r["methods"]),NAMES)
            self.assertEqual(r["size"],checked_size(r["m"],128,"arbor"))
        for m,k in ((271,128),(272,127)):
            with self.assertRaises(ValueError):
                checked_size(m,k,"quads")

    def test_differences(self):
        for job in jobs_for(offline=True).values():
            p = job[0]["jump"]
            jump = variable("jump",job)
            self.assertEqual(variable("plain",job),variable("hide",job))
            self.assertEqual(variable("hide",job)-jump,2*int(p["tails"]))
            self.assertEqual(variable("prime",job)-jump,int(p["large"]))
            self.assertGreaterEqual(variable("pair",job),jump)

    def test_whole_counts(self):
        jobs = jobs_for(offline=True)
        counts = {(r["case"],r["phase"],r["method"]):r for r in read(ROOT/"arm/counts.csv")}
        self.assertEqual(verify(jobs,counts),{"pairs":{1655},"empty":{1636},"tile":{2232}})
        c = next(iter(jobs))
        for name,field in (("pair","insns"),("hide","loads"),("jump","work_read_B"),("prime","insns"),
                           ("jump","allocated_B"),("tile-jump","work_write_B"),("center","dst_write_B")):
            record = counts[c,"full",name]
            old = record[field]
            record[field] = int(old)+1
            with self.assertRaises(ValueError):
                verify(jobs,counts)
            record[field] = old


if __name__=="__main__":
    unittest.main()
