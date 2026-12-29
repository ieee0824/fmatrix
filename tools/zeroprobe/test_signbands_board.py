"""Check ARM prices, signal-plane address changes and fixed endpoints."""
import unittest

from analyze import FOCUS, SETUP_FAMILIES, labels
from build_probe import event0, inventory, method_capacity, method_names
from effects import bands
from reuse import SIGNBANDS_TOTALS
from row_signbands_arm import jobs_for, verify
from row_signbands_plan import NAMES, ROOT, read, transpose


class Signbands(unittest.TestCase):
    def test_rows(self):
        data=bytes(range(60))
        self.assertEqual(transpose(data,(8,4,4,4))[:24],data[:8]+data[20:28]+data[40:48])
        self.assertEqual(transpose(data,(4,4,4,2,2,2,2))[-6:],data[18:20]+data[38:40]+data[58:])
        with self.assertRaises(ValueError):
            transpose(data[:-1],(8,4,4,4))

    def test_signbands(self):
        f="signbands"
        self.assertIn(f,SETUP_FAMILIES)
        self.assertEqual(tuple(method_names(f)),NAMES)
        self.assertEqual(event0(f),"dep")
        self.assertGreaterEqual(method_capacity(f),len(NAMES))
        book=inventory(suite=f,offline=True)
        jobs=jobs_for(offline=True)
        self.assertEqual(len(book),42)
        self.assertEqual(tuple(r["case"] for r in book),tuple(jobs))
        self.assertEqual(len(list(labels(book))),190)
        focus=FOCUS[f].split()
        self.assertEqual(len(focus),47)
        self.assertTrue(set(SIGNBANDS_TOTALS)<=set(focus))
        self.assertEqual(len(SIGNBANDS_TOTALS),10)
        self.assertIn("p256/signs44",focus)
        self.assertEqual(sum(r["m"]>=1024 for r in book),9)
        for r in book:
            c=r["case"]
            p=jobs[c][1]
            self.assertEqual(bands(f,c,r["m"]),p["band"])
            self.assertEqual((r["code"],r["k"],r["size"]),(66,128,int(p["frame_B"])))
            self.assertEqual(tuple(q["method"] for q in r["methods"]),NAMES)
        counts=read(ROOT/"arm/counts.csv")
        data={(r["case"],r["phase"],r["method"]):r for r in counts}
        self.assertEqual(len(data),len(counts))
        self.assertEqual(verify(jobs,data),840)
        for k in ("insns","allocated_B","work_write_B","dst_read_B"):
            t=data["signbands-independent-257","full","p256"]
            old=t[k]
            t[k]=str(int(old)+1)
            with self.assertRaises(ValueError):
                verify(jobs,data)
            t[k]=old


if __name__=="__main__":
    unittest.main()
