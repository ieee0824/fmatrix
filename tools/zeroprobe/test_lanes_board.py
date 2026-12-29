"""Check bit collection and identical execution with different preparations."""
import unittest

from analyze import FOCUS, SETUP_FAMILIES, labels
from build_probe import event0, inventory, method_capacity, method_names
from effects import bands
from reuse import LANES_TOTALS
from row_lanes_arm import jobs_for, verify, NAMES, READER, ROOT, read


class Lanes(unittest.TestCase):
    def test_word(self):
        # Each input bit has a different destination. OR only combines
        # disjoint singleton bits once the byte check has succeeded.
        mask = 0xffffffff
        for i in range(32):
            x = 1<<(8*(i%4)+1)
            d = (-1,3,0,4,1,5,2,6)[i//4]
            p = x>>1 if d<0 else x<<d
            for shift, active in ((7,0x00aa00aa),(14,0x0000cccc)):
                z = (p^(p>>shift))&active
                p ^= z | (z<<shift)
            self.assertEqual(p,1<<i)
        for i in range(4):
            for b in range(256):
                x = (mask ^ (255<<(8*i))) | b<<(8*i)
                t = ((x&0x7f7f7f7f)+0x01010101)^(x&0x80808080)
                self.assertEqual(t,((b+1)&255)<<(8*i))
                self.assertEqual(t&~0x02020202 == 0,b in (1,255))

    def test_lanes(self):
        f="lanes"
        self.assertIn(f,SETUP_FAMILIES)
        self.assertEqual(tuple(method_names(f)),NAMES)
        self.assertEqual(event0(f),"dep")
        self.assertGreaterEqual(method_capacity(f),len(NAMES))
        book=inventory(suite=f,offline=True)
        jobs=jobs_for(offline=True)
        self.assertEqual(len(book),42)
        self.assertEqual(tuple(r["case"] for r in book),tuple(jobs))
        self.assertEqual(len(list(labels(book))),91)
        focus=FOCUS[f].split()
        self.assertEqual(len(focus),21)
        self.assertTrue(set(LANES_TOTALS)<=set(focus))
        self.assertEqual(len(LANES_TOTALS),13)
        self.assertIn("lane2/rawpass",focus)
        self.assertIn("lane4/join4",focus)
        self.assertEqual(sum(r["m"]>=1024 for r in book),9)
        for r in book:
            c=r["case"]
            p=jobs[c][1]
            for n,old in READER.items():
                self.assertEqual(jobs[c][0][n]["left_sha"],jobs[c][0][old]["left_sha"])
            self.assertEqual(bands(f,c,r["m"]),p["band"])
            self.assertEqual((r["code"],r["k"],r["size"]),(70,128,int(p["frame_B"])))
            self.assertEqual(tuple(q["method"] for q in r["methods"]),NAMES)
        counts=read(ROOT/"arm/counts.csv")
        data={(r["case"],r["phase"],r["method"]):r for r in counts}
        self.assertEqual(len(data),len(counts))
        self.assertEqual(verify(jobs,data),588)
        for k in ("insns","allocated_B","work_write_B","dst_read_B"):
            t=data["signbands-independent-257","full","lane4"]
            old=t[k]
            t[k]=str(int(old)+1)
            with self.assertRaises(ValueError):
                verify(jobs,data)
            t[k]=old


if __name__=="__main__":
    unittest.main()
