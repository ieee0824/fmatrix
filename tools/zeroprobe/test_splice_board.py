"""Constrain the block-order comparison to the unchanged ternary panel."""
from collections import Counter
import unittest

from analyze import FOCUS, SETUP_FAMILIES
from build_probe import SIGNED_HINTS, checked_size, event0, inventory
from effects import bands
from reuse import SPLICE_TOTALS
from row_splice_arm import NAMES, ROOT, jobs_for, read, verify


class SpliceBoard(unittest.TestCase):
    def test_registration(self):
        rows = inventory(offline=True,suite="splice")
        self.assertEqual((len(rows),max(r["size"] for r in rows)),(26,737440))
        self.assertEqual(event0("splice"),"dep")
        self.assertIn("splice",SETUP_FAMILIES)
        self.assertEqual(SIGNED_HINTS["splice"],(80,36))
        pairs = set(FOCUS["splice"].split())
        self.assertEqual((len(pairs),len(set(SPLICE_TOTALS))),(30,22))
        self.assertTrue(set(SPLICE_TOTALS)<=pairs)
        for name in pairs:
            self.assertTrue(set(name.split("/"))<=set(NAMES))
        audit = read(ROOT/"cases.csv")
        for r,v in zip(rows,audit,strict=True):
            self.assertEqual((r["code"],r["case"]),(58,v["case"]))
            self.assertEqual(bands("splice",r["case"],r["m"]),v["band"])
            self.assertEqual(tuple(m["method"] for m in r["methods"]),NAMES)
            self.assertEqual(r["size"],checked_size(r["m"],128,"splice",int(v["aux_B"])))
            self.assertEqual(r["size"],int(v["frame_B"]))
        self.assertEqual(Counter(r["band"] for r in audit)["difference"],14)
        for m in (1,256,4096):
            self.assertLess(checked_size(m,128,"splice",80+36*m),4<<20)
            for n in (64+18*m,None,81+36*m,79+36*m):
                with self.assertRaises(ValueError):
                    checked_size(m,128,"splice",n)
        with self.assertRaises(ValueError):
            bands("splice","trit-light-509",509)

    def test_complete(self):
        jobs = jobs_for(offline=True)
        counts = {(r["case"],r["phase"],r["method"]):r for r in read(ROOT/"arm/counts.csv")}
        self.assertEqual(verify(jobs,counts),520)
        c = next(iter(jobs))
        for n in NAMES:
            for phase,k in (("setup","allocated_B"),("full","insns"),("full","work_read_B"),
                            ("full","work_write_B"),("full","dst_write_B"),("full","dst_read_B")):
                r = counts[c,phase,n]
                old = r[k]
                r[k] = int(old)+1
                with self.assertRaises(ValueError):
                    verify(jobs,counts)
                r[k] = old


if __name__=="__main__":
    unittest.main()
