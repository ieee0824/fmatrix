"""The validation run changes the approved inputs, not the kernel or the choices."""
from collections import Counter
import unittest

from analyze import FOCUS, SETUP_FAMILIES
from build_probe import checked_size, event0, inventory, method_names
from effects import bands
from row_hold_arm import NAMES, N, ROOT, jobs_for, read, verify
from trit_book_review import selections
from trit_hold import BANDS, paired, panels


class HoldBoard(unittest.TestCase):
    def test_transforms(self):
        self.assertEqual(paired([(2,4,5),(0,4,6),(1,0,0),(2,1,0)]),[(1,0,-1),(-1,-1,0)])
        source = [tuple(range(129))]
        a,b = panels("f","feat",source)
        self.assertEqual(a[2][0],tuple(range(128)))
        self.assertEqual(b[2][0],(128,)+(0,)*127)
        with self.assertRaises(ValueError):
            paired(source)

    def test_protocol(self):
        jobs = inventory(suite="hold",offline=True)
        self.assertEqual(len(jobs),N)
        self.assertEqual(method_names("hold"),method_names("book"))
        self.assertEqual(event0("hold"),"dep")
        self.assertIn("hold",SETUP_FAMILIES)
        self.assertEqual(FOCUS["hold"],FOCUS["book"])
        got = Counter()
        for job,r in zip(jobs,read(ROOT/"cases.csv"),strict=True):
            c,m = job["case"],job["m"]
            self.assertEqual((job["code"],job["family"],c),(59,"hold",r["case"]))
            self.assertEqual(job["size"],checked_size(m,128,"hold",int(r["aux_B"])))
            self.assertEqual(tuple(v["method"] for v in job["methods"]),NAMES)
            self.assertEqual(bands("hold",c,m),r["band"])
            got[r["band"]] += 1
        self.assertEqual(got,BANDS)
        for name,m in (("book-fac-0",500),("hold-letters-0-2",2952),("hold-spoken-2-0",3119),
                       ("hold-width42-257",4096),("hold-unknown-1021",1021),("hold-fac-0",501)):
            with self.assertRaises(ValueError):
                bands("hold",name,m)

    def test_choices(self):
        rows = selections(read(ROOT/"cases.csv"),read(ROOT/"plans.csv"))
        self.assertEqual(len(rows),12*N)
        for r,s in zip(rows,read(ROOT/"selected.csv"),strict=True):
            self.assertEqual({k:str(v) for k,v in r.items()},s)
            self.assertLessEqual(r["work_B"],r["cap_B"])
            self.assertIn(r["method"],NAMES[:16])

    def test_counts(self):
        jobs = jobs_for(offline=True)
        raw = read(ROOT/"arm/counts.csv")
        self.assertEqual(len(raw),N*len(NAMES)*2)
        counts = {(r["case"],r["phase"],r["method"]):r for r in raw}
        self.assertEqual(verify(jobs,counts),600)


if __name__=="__main__":
    unittest.main()
