"""Certify the shared signed headers, ARM counts and recipe placement."""
from collections import Counter
import unittest

from analyze import FOCUS, SETUP_FAMILIES
from build_probe import INTEGRATED, RECIPE_FAMILIES, checked_size, event0, frame_layout, inventory
from effects import bands
from reuse import RIBBON_TOTALS
from row_ribbon_arm import NAMES, ROOT, arbor, jobs_for, read, verify, SCANS
from schedule import header


class RibbonBoard(unittest.TestCase):
    def test_registered_cases(self):
        rows = inventory(offline=True,suite="ribbon")
        self.assertEqual(frame_layout("ribbon"),frame_layout("arbor"))
        self.assertEqual(event0("ribbon"),"dep")
        self.assertEqual(header("ribbon"),header("duo"))
        self.assertIn("ribbon",SETUP_FAMILIES)
        self.assertIn("ribbon",RECIPE_FAMILIES)
        self.assertNotIn("ribbon",INTEGRATED)
        fixed = FOCUS["ribbon"].split()
        self.assertEqual(len(set(fixed)),17)
        self.assertEqual(len(set(RIBBON_TOTALS)),11)
        self.assertTrue(set(RIBBON_TOTALS)<=set(fixed))
        for pair in fixed:
            self.assertTrue(set(pair.split("/"))<=set(NAMES))
        self.assertEqual(Counter(bands("ribbon",r["case"],r["m"]) for r in rows),arbor.host.BANDS)
        for r in rows:
            self.assertEqual(r["code"],47)
            self.assertEqual(tuple(m["method"] for m in r["methods"]),NAMES)
            self.assertEqual(r["size"],checked_size(r["m"],128,"arbor"))
        for m,k in ((271,128),(272,127)):
            with self.assertRaises(ValueError):
                checked_size(m,k,"ribbon")

        with self.assertRaises(ValueError):
            bands("ribbon","arbor-corpus-mnist-1",10000)

    def test_plans(self):
        jobs = jobs_for(offline=True)
        for plan,row,_,_,book in jobs.values():
            self.assertEqual(row["hint"],plan["jump"]["terms"])
            self.assertEqual(tuple(book),SCANS)
            self.assertEqual(book["plain"]["sha256"],plan["jump"]["sha256"])
        self.assertEqual(sum(int(j[-1]["cross"]["scan"]) for j in jobs.values()),13924154)
        self.assertEqual(sum(int(j[-1]["expand"]["opened"]) for j in jobs.values()),44402)

    def test_whole_counts(self):
        jobs = jobs_for(offline=True)
        counts = {(r["case"],r["phase"],r["method"]):r for r in read(ROOT/"arm/counts.csv")}
        self.assertEqual(verify(jobs,counts),630)
        c = next(iter(jobs))
        for phase,name,field in (("full","cross","insns"),("full","sized","loads"),
                                 ("full","expand","work_read_B"),("full","greedy","insns"),
                                 ("full","lines","allocated_B"),("full","repeat","work_write_B"),
                                 ("full","plain","dst_write_B"),("setup","together","dst_read_B"),
                                 ("setup","single","dst_write_B"),("setup","plain","allocated_B"),
                                 ("setup","cross","allocated_B")):
            record = counts[c,phase,name]
            old = record[field]
            record[field] = int(old)+1
            with self.assertRaises(ValueError):
                verify(jobs,counts)
            record[field] = old


if __name__=="__main__":
    unittest.main()
