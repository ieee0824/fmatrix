"""Ensure fast preparation does not change the multiplication or charge a different search."""
import unittest

from test_ribbon_board import check_registration
from reuse import COMPACT512_TOTALS
from row_compact512_arm import FAST, NAMES, ROOT, distinct, jobs_for, read, verify
import search_envelope as host


class Compact512Board(unittest.TestCase):
    def test_register(self):
        check_registration(self,"compact512",52,20,20,NAMES,COMPACT512_TOTALS)
        self.assertEqual(host.sources("compact512"),host.sources("pairs512"))
        for name,old in FAST.items():
            for mode in ("combined","joined","ready"):
                self.assertEqual(host.search(name,mode),host.search(old,mode))
                self.assertEqual(host.search(name,mode),"" if mode=="ready" else mode)

    def test_reserve(self):
        for m in (1,127,255,256,257,512,515):
            tiles = (m+255)//256
            self.assertEqual(distinct(m,0),tiles)
            self.assertEqual(distinct(m,128*m),tiles)
            self.assertEqual(distinct(m,64*m),129*(m//256)+min(129,m%256))
        totals = [0]*3
        for *_,book in jobs_for(offline=True).values():
            for j,name in enumerate(("fast-serial","fast-half","fast-top")):
                totals[j] += int(book[name]["backing_B"])
        self.assertEqual(totals,[3554986,3658601,3112089])

    def test_costs(self):
        jobs = jobs_for(offline=True)
        records = read(ROOT/"arm/counts.csv")
        counts = {(r["case"],r["phase"],r["method"]):r for r in records}
        self.assertEqual(verify(jobs,counts),672)
        for name,phase,k in (("fast-half","setup","allocated_B"),("half","full","insns"),
                             ("fast-serial","full","read_B"),("fast-ahead","full","work_read_B"),
                             ("ahead","full","insns"),("fast-top","full","taken"),
                             ("batch","setup","dst_write_B"),("word4","full","stack_write_B")):
            r = counts[next(iter(jobs)),phase,name]
            old = r[k]
            r[k] = int(old)+1
            with self.assertRaises(ValueError):
                verify(jobs,counts)
            r[k] = old


if __name__=="__main__":
    unittest.main()
