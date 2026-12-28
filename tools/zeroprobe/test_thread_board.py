"""Check exact, carried and bounded plans and the spare end marker."""
from copy import deepcopy
import unittest

from test_ribbon_board import check_registration
from reuse import THREAD_TOTALS
from row_thread_arm import NAMES, ROOT, PACKERS, jobs_for, read, validate, verify


class ThreadBoard(unittest.TestCase):
    def test_registered_cases(self):
        check_registration(self,"thread",48,22,15,NAMES,THREAD_TOTALS)

    def test_plans(self):
        jobs = jobs_for(offline=True)
        self.assertEqual(sum(int(j[-1]["gap"]["stop"]) for j in jobs.values()),36)
        self.assertEqual(sum(int(j[-1]["bridge"]["backing_B"]) for j in jobs.values()),2591038)
        c = next(iter(jobs))
        j = jobs[c]
        self.assertEqual(tuple(j[-1]),PACKERS)
        for method,field in (("pair","scan"),("bridge","backing_B"),("gap","stop"),
                             ("reed-go","words"),("clasp","moved_B")):
            bad = deepcopy(j[-1])
            bad[method][field] = str(int(bad[method][field])+10000000)
            with self.assertRaises(ValueError):
                validate(c,j,bad)

    def test_whole_counts(self):
        jobs = jobs_for(offline=True)
        counts = {(r["case"],r["phase"],r["method"]):r for r in read(ROOT/"arm/counts.csv")}
        self.assertEqual(verify(jobs,counts),672)
        c = next(iter(jobs))
        for phase,name,field in (("full","bridge","insns"),("full","clasp","loads"),
                                 ("full","gap","work_read_B"),("full","greedy","insns"),
                                 ("full","reed-go","allocated_B"),("full","thread","work_write_B"),
                                 ("full","pair","dst_write_B"),("setup","protect","dst_read_B"),
                                 ("setup","gap","dst_write_B"),("setup","clasp","allocated_B"),
                                 ("setup","reed","allocated_B")):
            record = counts[c,phase,name]
            old = record[field]
            record[field] = int(old)+1
            with self.assertRaises(ValueError):
                verify(jobs,counts)
            record[field] = old


if __name__=="__main__":
    unittest.main()
