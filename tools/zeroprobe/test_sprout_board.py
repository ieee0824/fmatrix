"""Certify the hint, preparation budget and unchanged product traces."""
from collections import Counter
import unittest

from analyze import FOCUS, SETUP_FAMILIES
from build_probe import INTEGRATED, RECIPE_FAMILIES, checked_size, event0, frame_layout, inventory
from effects import bands
from reuse import SPROUT_TOTALS
from row_sprout_arm import NAMES, ROOT, arbor, jobs_for, read, verify, arena, PACKERS
from schedule import header


class SproutBoard(unittest.TestCase):
    def test_registered_cases(self):
        rows = inventory(offline=True,suite="sprout")
        self.assertEqual(frame_layout("sprout"),frame_layout("arbor"))
        self.assertEqual(event0("sprout"),"dep")
        self.assertEqual(header("sprout"),header("duo"))
        self.assertIn("sprout",SETUP_FAMILIES)
        self.assertIn("sprout",RECIPE_FAMILIES)
        self.assertNotIn("sprout",INTEGRATED)
        fixed = FOCUS["sprout"].split()
        self.assertEqual(len(set(fixed)),17)
        self.assertEqual(len(set(SPROUT_TOTALS)),13)
        self.assertTrue(set(SPROUT_TOTALS)<=set(fixed))
        for pair in fixed:
            self.assertTrue(set(pair.split("/"))<=set(NAMES))
        self.assertEqual(Counter(bands("sprout",r["case"],r["m"]) for r in rows),arbor.host.BANDS)
        for r in rows:
            self.assertEqual(r["code"],46)
            self.assertEqual(tuple(m["method"] for m in r["methods"]),NAMES)
            self.assertEqual(r["size"],checked_size(r["m"],128,"arbor"))
        for m,k in ((271,128),(272,127)):
            with self.assertRaises(ValueError):
                checked_size(m,k,"sprout")

        with self.assertRaises(ValueError):
            bands("sprout","arbor-corpus-mnist-1",10000)

    def test_reservation(self):
        jobs = jobs_for(offline=True)
        hints = active = 0
        for job in jobs.values():
            plan,row,_,_ = job
            hints += int(row["hint"])
            active += int(row["active"])
            self.assertEqual(row["hint"],plan["jump"]["terms"])
            a = arena("twice",job)
            self.assertEqual(a,arena("sized",job))
            self.assertLess(a,arena("block",job))
            self.assertEqual(arena("scalar",job),arena("sweep",job))
            self.assertEqual(len(PACKERS),6)
        self.assertEqual((hints,active),(2315302,716610))

    def test_whole_counts(self):
        jobs = jobs_for(offline=True)
        counts = {(r["case"],r["phase"],r["method"]):r for r in read(ROOT/"arm/counts.csv")}
        self.assertEqual(verify(jobs,counts),588)
        c = next(iter(jobs))
        for phase,name,field in (("full","block","insns"),("full","sweep","loads"),
                                 ("full","jump","work_read_B"),("full","scalar","insns"),
                                 ("full","twice","allocated_B"),("full","tile-jump","work_write_B"),
                                 ("full","stripe","dst_write_B"),("setup","block","allocated_B"),
                                 ("setup","sized","allocated_B")):
            record = counts[c,phase,name]
            old = record[field]
            record[field] = int(old)+1
            with self.assertRaises(ValueError):
                verify(jobs,counts)
            record[field] = old


if __name__=="__main__":
    unittest.main()
