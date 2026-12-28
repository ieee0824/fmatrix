"""Verify single-vector frames, staged simultaneous controls and signed costs."""
import unittest

from analyze import FOCUS, SETUP_FAMILIES
from build_probe import checked_size, event0, inventory, method_capacity, method_names
from effects import bands
from reuse import ONECOL_TOTALS
from row_onecol_arm import NAMES, ROOT, jobs_for, read, verify


class OnecolBoard(unittest.TestCase):
    def test_frames(self):
        self.assertEqual(tuple(method_names("onecol")),NAMES)
        self.assertIn("onecol",SETUP_FAMILIES)
        self.assertEqual(event0("onecol"),"dep")
        self.assertGreaterEqual(method_capacity("onecol"),len(NAMES))
        pairs = FOCUS["onecol"].split()
        self.assertEqual(len(pairs),21)
        self.assertEqual(len(set(pairs)),len(pairs))
        self.assertEqual(len(set(ONECOL_TOTALS)),11)
        self.assertTrue(set(ONECOL_TOTALS)<=set(pairs))
        for pair in pairs:
            a,b = pair.split("/")
            self.assertTrue(a in NAMES and b in NAMES and a!=b)
        for item,r in zip(inventory(suite="onecol",offline=True),read(ROOT/"cases.csv"),strict=True):
            c,m = item["case"],item["m"]
            self.assertEqual((item["code"],item["family"],c),(64,"onecol",r["case"]))
            self.assertEqual(item["size"],checked_size(m,128,"onecol",0))
            self.assertEqual(tuple(x["method"] for x in item["methods"]),NAMES)
            self.assertEqual(bands("onecol",c,m),r["band"])
        for m,k,n in ((0,128,0),(4097,128,0),(100,128,1),(8,127,0),(1,128,None)):
            with self.assertRaises(ValueError):
                checked_size(m,k,"onecol",n)
        for c,m in (("book-sign-509",509),("onecol-book-sign-509",508),("onecol-book-sign-1",1)):
            with self.assertRaises(ValueError):
                bands("onecol",c,m)

    def test_counters(self):
        jobs = jobs_for(offline=True)
        rows = read(ROOT/"arm/counts.csv")
        data = {(p["case"],p["phase"],p["method"]):p for p in rows}
        self.assertEqual(len(data),len(rows))
        self.assertEqual(verify(jobs,data),616)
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
