"""The signed readers consume exactly the original book and hold inputs."""
import unittest

from analyze import FOCUS, SETUP_FAMILIES
from build_probe import checked_size, event0, inventory, method_names
from effects import bands
from reuse import GRAY_TOTALS
from row_gray_arm import NAMES, ROOT, jobs_for, read, verify


class GrayBoard(unittest.TestCase):
    def test_protocol(self):
        jobs = inventory(suite="gray",offline=True)
        self.assertEqual(len(jobs),56)
        self.assertEqual(tuple(method_names("gray")),NAMES)
        self.assertEqual(event0("gray"),"dep")
        self.assertIn("gray",SETUP_FAMILIES)
        pairs = FOCUS["gray"].split()
        self.assertEqual(len(pairs),54)
        self.assertEqual(len(set(pairs)),54)
        self.assertEqual(len(GRAY_TOTALS),38)
        self.assertEqual(len(set(GRAY_TOTALS)),38)
        self.assertTrue(set(GRAY_TOTALS)<=set(pairs))
        for pair in pairs:
            a,b = pair.split("/")
            self.assertTrue(a in NAMES and b in NAMES and a!=b)
        for job,r in zip(jobs,read(ROOT/"cases.csv"),strict=True):
            c,m = job["case"],job["m"]
            self.assertEqual((job["code"],job["family"],c),(61,"gray",r["case"]))
            self.assertEqual(job["size"],checked_size(m,128,"gray",int(r["aux_B"])))
            self.assertEqual(tuple(v["method"] for v in job["methods"]),NAMES)
            self.assertEqual(bands("gray",c,m),r["band"])
        for c,m in (("gray-difference",509),("book-letters-0-2",2952),("hold-fac-0",501)):
            with self.assertRaises(ValueError):
                bands("gray",c,m)

    def test_counts(self):
        jobs = jobs_for(offline=True)
        raw = read(ROOT/"arm/counts.csv")
        self.assertEqual(len(raw),56*20*2)
        counts = {(r["case"],r["phase"],r["method"]):r for r in raw}
        self.assertEqual(verify(jobs,counts),1120)
        for k in ("work_write_B","dst_read_B","insns","allocated_B"):
            record = counts[next(iter(jobs)),"full","walk2"]
            old = record[k]
            record[k] = str(1+int(old))
            with self.assertRaises(ValueError):
                verify(jobs,counts)
            record[k] = old


if __name__=="__main__":
    unittest.main()
