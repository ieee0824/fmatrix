"""Keep the sign operands, two-pass lower bound and scan prices fixed."""
import unittest

from analyze import FOCUS, SETUP_FAMILIES, labels
from build_probe import event0, inventory, method_capacity, method_names
from effects import bands
from reuse import PASSES_TOTALS
from row_passes_arm import jobs_for, verify, NAMES, ROOT, read
from sign_passes import BASE, COL, price


class Passes(unittest.TestCase):
    def test_slots(self):
        def slots(groups):
            width, wider = divmod(128,groups)
            return (groups+wider)<<width
        self.assertEqual((COL[-1],BASE[-1]),(64,512))
        for limit,n in ((512,32),(1024,24)):
            self.assertEqual(slots(n),limit)
            self.assertTrue(all(slots(k)>limit for k in range(1,n)))
        for m in (1,2,65,2048,4096):
            for mode in range(4):
                p = price(m,mode)
                self.assertEqual(p["left"],m*(16 if mode<2 else 24))
                self.assertEqual(p["table_read"],192*m)
                self.assertEqual((p["table_write"],p["read"],p["write"]),(8192,8*m,24*m))

    def test_passes(self):
        f="passes"
        self.assertIn(f,SETUP_FAMILIES)
        self.assertEqual(tuple(method_names(f)),NAMES)
        self.assertEqual(event0(f),"dep")
        self.assertGreaterEqual(method_capacity(f),len(NAMES))
        book=inventory(suite=f,offline=True)
        jobs=jobs_for(offline=True)
        self.assertEqual(len(book),42)
        self.assertEqual(tuple(r["case"] for r in book),tuple(jobs))
        self.assertEqual(len(list(labels(book))),36)
        focus=FOCUS[f].split()
        self.assertEqual(len(focus),16)
        self.assertTrue(set(PASSES_TOTALS)<=set(focus))
        self.assertEqual(len(PASSES_TOTALS),8)
        self.assertIn("rawpass/signs44",focus)
        self.assertIn("steppass/planes4",focus)
        self.assertEqual(sum(r["m"]>=1024 for r in book),9)
        for r in book:
            c=r["case"]
            p=jobs[c][1]
            self.assertEqual(bands(f,c,r["m"]),p["band"])
            self.assertEqual((r["code"],r["k"],r["size"]),(68,128,int(p["frame_B"])))
            self.assertEqual(tuple(q["method"] for q in r["methods"]),NAMES)
        counts=read(ROOT/"arm/counts.csv")
        data={(r["case"],r["phase"],r["method"]):r for r in counts}
        self.assertEqual(len(data),len(counts))
        self.assertEqual(verify(jobs,data),378)
        for k in ("insns","allocated_B","work_write_B","dst_read_B"):
            t=data["signbands-independent-257","full","rawpass"]
            old=t[k]
            t[k]=str(int(old)+1)
            with self.assertRaises(ValueError):
                verify(jobs,data)
            t[k]=old


if __name__=="__main__":
    unittest.main()
