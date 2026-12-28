"""Check the paired endpoints and identical one-bit input streams."""
import unittest

from analyze import FOCUS, SETUP_FAMILIES, labels
from build_probe import event0, inventory, method_capacity, method_names
from effects import bands
from reuse import SEAMS_TOTALS
from row_seams_arm import jobs_for, verify, NAMES, ROOT, read
from sign_seams import COL, WIDTH, price


class Seams(unittest.TestCase):
    def test_slots(self):
        self.assertEqual((COL[-1], sum(1<<w for w in WIDTH)), (32,448))
        # Recover the five actual offsets used by LDRD from the same
        # 32-bit word. Exhaust one position at a time with the adjacent
        # ranks at either end of their range.
        for i,w in enumerate(WIDTH):
            for left in (0,0xffffffff):
                for code in range(1<<w):
                    x = left ^ (code<<COL[i])
                    ranks = [(x>>b)&((1<<s)-1) for b,s in zip(COL,WIDTH)]
                    for j in (0,2,4):
                        ranks[j] ^= (1<<WIDTH[j])-1
                    addr = (127-(x&127),127+((x>>7)&127),
                            318-((x>>14)&63),318+((x>>20)&63),318+((~(x>>26))&127))
                    self.assertEqual(addr,tuple(a+r for a,r in zip((0,127,255,318,382),ranks)))
        for m in (1,2,3,4,5,6,7,8,65,2048,4096):
            for mode in range(6):
                p = price(m,mode)
                self.assertEqual((p["left"],p["table_read"]),(16*m,160*m))
                self.assertEqual((p["table_write"],p["read"],p["write"]),(14336,24*m,40*m))
                self.assertEqual(p["table"],3568 if mode>=3 else 3584)

    def test_seams(self):
        f="seams"
        self.assertIn(f,SETUP_FAMILIES)
        self.assertEqual(tuple(method_names(f)),NAMES)
        self.assertEqual(event0(f),"dep")
        self.assertGreaterEqual(method_capacity(f),len(NAMES))
        book=inventory(suite=f,offline=True)
        jobs=jobs_for(offline=True)
        self.assertEqual(len(book),42)
        self.assertEqual(tuple(r["case"] for r in book),tuple(jobs))
        self.assertEqual(len(list(labels(book))),55)
        focus=FOCUS[f].split()
        self.assertEqual(len(focus),18)
        self.assertTrue(set(SEAMS_TOTALS)<=set(focus))
        self.assertEqual(len(SEAMS_TOTALS),10)
        self.assertIn("join4/rawpass",focus)
        self.assertIn("join4/turn2",focus)
        self.assertEqual(sum(r["m"]>=1024 for r in book),9)
        for r in book:
            c=r["case"]
            p=jobs[c][1]
            self.assertEqual(len({jobs[c][0][n]["left_sha"] for n in NAMES[5:]}),1)
            self.assertEqual(bands(f,c,r["m"]),p["band"])
            self.assertEqual((r["code"],r["k"],r["size"]),(69,128,int(p["frame_B"])))
            self.assertEqual(tuple(q["method"] for q in r["methods"]),NAMES)
        counts=read(ROOT/"arm/counts.csv")
        data={(r["case"],r["phase"],r["method"]):r for r in counts}
        self.assertEqual(len(data),len(counts))
        self.assertEqual(verify(jobs,data),462)
        for k in ("insns","allocated_B","work_write_B","dst_read_B"):
            t=data["signbands-independent-257","full","join4"]
            old=t[k]
            t[k]=str(int(old)+1)
            with self.assertRaises(ValueError):
                verify(jobs,data)
            t[k]=old


if __name__=="__main__":
    unittest.main()
