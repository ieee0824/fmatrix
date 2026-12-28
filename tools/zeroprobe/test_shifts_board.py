"""Check local repairs against the unchanged operands of the previous trial."""
from collections import Counter
import unittest

from analyze import FOCUS, SETUP_FAMILIES
from build_probe import INTEGRATED, event0, frame_layout, inventory
from effects import bands
from row_shifts_arm import NAMES, ROOT, jobs_for, read, prior, verify
from reuse import SHIFTS_TOTALS
from schedule import header


class ShiftsBoard(unittest.TestCase):
    def test_registered_cases(self):
        rows = inventory(offline=True,suite="shifts")
        self.assertEqual(frame_layout("shifts"),frame_layout("turns"))
        self.assertEqual(event0("shifts"),"dep")
        self.assertEqual(header("shifts"),header("duo"))
        self.assertIn("shifts",SETUP_FAMILIES)
        self.assertNotIn("shifts",INTEGRATED)
        fixed = FOCUS["shifts"].split()
        self.assertEqual(len(set(fixed)),18)
        self.assertTrue(set(SHIFTS_TOTALS)<=set(fixed))
        for pair in fixed:
            self.assertTrue(set(pair.split("/"))<=set(NAMES))
        self.assertEqual(Counter(bands("shifts",r["case"],r["m"]) for r in rows),prior.turns.BANDS)
        for r,old in zip(rows,inventory(offline=True,suite="overlap"),strict=True):
            self.assertEqual(r["code"],42)
            self.assertEqual(tuple(m["method"] for m in r["methods"]),NAMES)
            for k in ("m","k","case","size"):
                self.assertEqual(r[k],old[k])

    def test_counters(self):
        jobs = jobs_for(offline=True)
        counts = {(r["case"],r["phase"],r["method"]):r for r in read(ROOT/"arm/counts.csv")}
        for c,(_,r,_) in jobs.items():
            self.assertEqual(bands("shifts",c,r["m"]),r["band"])
            for a,b in (("tuned","local"),("book","cached"),("bypass","aligned"),("path","tuned")):
                for field in ("insns","left_B","work_B","work_write_B","work_read_B","dst_write_B"):
                    self.assertEqual(counts[c,"full",a][field],counts[c,"full",b][field])
        verify(jobs,counts)


if __name__=="__main__":
    unittest.main()
