"""Check the exact decision, the control with no early stop and all eight signed methods."""
import unittest

from analyze import FOCUS, SETUP_FAMILIES
from build_probe import checked_size, event0, inventory, method_capacity, method_names
from effects import bands
from reuse import GUARDCOL_TOTALS
from row_guardcol_arm import NAMES, ROOT, jobs_for, read, verify


class GuardcolBoard(unittest.TestCase):
    def test_frames(self):
        self.assertEqual(tuple(method_names("guardcol")),NAMES)
        self.assertIn("guardcol",SETUP_FAMILIES)
        self.assertEqual(event0("guardcol"),"dep")
        self.assertGreaterEqual(method_capacity("guardcol"),len(NAMES))
        pairs = FOCUS["guardcol"].split()
        self.assertEqual(len(pairs),15)
        self.assertEqual(len(set(pairs)),len(pairs))
        self.assertEqual(len(set(GUARDCOL_TOTALS)),11)
        self.assertTrue(set(GUARDCOL_TOTALS)<=set(pairs))
        for pair in pairs:
            a,b = pair.split("/")
            self.assertTrue(a in NAMES and b in NAMES and a!=b)
        for item,r in zip(inventory(suite="guardcol",offline=True),read(ROOT/"cases.csv"),strict=True):
            c,m = item["case"],item["m"]
            self.assertEqual((item["code"],item["family"],c),(65,"guardcol",r["case"]))
            self.assertEqual(item["size"],checked_size(m,128,"guardcol",0))
            self.assertEqual(tuple(x["method"] for x in item["methods"]),NAMES)
            self.assertEqual(bands("guardcol",c,m),r["band"])
        for m,k,n in ((0,128,0),(4097,128,0),(100,128,1),(8,127,0),(1,128,None)):
            with self.assertRaises(ValueError):
                checked_size(m,k,"guardcol",n)
        for c,m in (("book-sign-509",509),("guardcol-book-sign-509",508),("guardcol-book-sign-1",1)):
            with self.assertRaises(ValueError):
                bands("guardcol",c,m)

    def test_counters(self):
        jobs = jobs_for(offline=True)
        rows = read(ROOT/"arm/counts.csv")
        data = {(p["case"],p["phase"],p["method"]):p for p in rows}
        self.assertEqual(len(data),len(rows))
        self.assertEqual(verify(jobs,data),576)
        for phase,key in (("full","insns"),("full","work_read_B"),("setup","allocated_B"),
                          ("full","dst_write_B"),("full","work_write_B")):
            for name in NAMES:
                p = data[next(iter(jobs)),phase,name]
                old = p[key]
                p[key] = str(int(old)+1)
                with self.assertRaises(ValueError):
                    verify(jobs,data)
                p[key] = old


if __name__=="__main__":
    unittest.main()
