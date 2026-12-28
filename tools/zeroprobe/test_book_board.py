"""Check the signed command directory and table selection before using the processor."""
from collections import Counter
import unittest

from analyze import FOCUS, SETUP_FAMILIES
from build_probe import BOOK_FAMILIES, checked_size, event0, inventory
from effects import bands
from reuse import BOOK_TOTALS
from row_book_arm import NAMES, ORIGINAL, ROOT, jobs_for, read, verify


class BookBoard(unittest.TestCase):
    def test_registration(self):
        rows = inventory(offline=True,suite="book")
        self.assertEqual((len(rows),max(r["size"] for r in rows)),(26,643264))
        self.assertEqual(event0("book"),"dep")
        self.assertIn("book",SETUP_FAMILIES)
        self.assertIn("book",BOOK_FAMILIES)
        pairs = set(FOCUS["book"].split())
        self.assertEqual((len(pairs),len(set(BOOK_TOTALS))),(41,27))
        # Tile comparisons include first-use controls. The corresponding
        # product comparison is already made on the byte-identical reader.
        for key in BOOK_TOTALS:
            a,b = key.split("/")
            self.assertTrue(key in pairs or ORIGINAL.get(a,a)+"/"+b in pairs)
        for name in pairs.union(BOOK_TOTALS):
            self.assertTrue(set(name.split("/"))<=set(NAMES))
        audit = read(ROOT/"cases.csv")
        for r,v in zip(rows,audit,strict=True):
            self.assertEqual((r["code"],r["case"]),(59,v["case"]))
            self.assertEqual(bands("book",r["case"],r["m"]),v["band"])
            self.assertEqual(tuple(m["method"] for m in r["methods"]),NAMES)
            self.assertEqual(r["size"],checked_size(r["m"],128,"book",int(v["aux_B"])))
            self.assertEqual(r["size"],int(v["frame_B"]))
        self.assertEqual(Counter(r["band"] for r in audit)["difference"],14)
        for m in (1,256,4096):
            self.assertLess(checked_size(m,128,"book",320),4<<20)
            for n in (319,None,0,(1<<20)+1):
                with self.assertRaises(ValueError):
                    checked_size(m,128,"book",n)
        with self.assertRaises(ValueError):
            bands("book","trit-light-509",509)

    def test_selected(self):
        from trit_book_review import selections
        out = selections(read(ROOT/"cases.csv"),read(ROOT/"plans.csv"))
        self.assertEqual(len(out),312)
        for a,b in zip(out,read(ROOT/"selected.csv"),strict=True):
            self.assertEqual({k:str(v) for k,v in a.items()},b)
            self.assertLessEqual(a["work_B"],a["cap_B"])
            self.assertNotIn(a["method"],NAMES[-4:])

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
