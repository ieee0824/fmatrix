"""Guard the registered 512-slot controls, predictions and all physical-plan totals."""
from copy import deepcopy
import unittest

from test_ribbon_board import check_registration
from reuse import PAIRS512_TOTALS
import search_envelope as env
from row_pairs512_arm import NAMES, PACKERS, ROOT, jobs_for, read, validate, verify


class Pairs512Board(unittest.TestCase):
    def test_registered_cases(self):
        check_registration(self,"pairs512",49,24,15,NAMES,PAIRS512_TOTALS,
                           ("batch/sized","batch/index","batch/word4","batch/word-rot"))
        self.assertEqual(set(PACKERS)&env.EXTENDED,set(PACKERS)-{"four","old3","oldtop"})
        self.assertEqual(env.scenarios("top","oldtop"),("ready","joined","combined"))
        self.assertEqual(env.scenarios("four","sized"),("ready","quick","sized"))

    def test_plans(self):
        jobs = jobs_for(offline=True)
        totals = {k:sum(int(j[-1][k]["scan"]) for j in jobs.values()) for k in PACKERS}
        self.assertEqual((totals["serial"],totals["half"]),(9676664,9243036))
        self.assertEqual(totals["old3"]-totals["four"],224746)
        self.assertEqual(totals["top"]-totals["triple"],-106174)
        self.assertEqual(totals["join8"]-totals["triple"],-319421)
        self.assertEqual(totals["save8"]-totals["triple"],-284429)
        self.assertEqual(sum(int(j[-1]["batch"]["backing_B"]) for j in jobs.values()),3112089)
        j = next(iter(jobs.values()))
        for method,field in (("triple","terms"),("top","pairs"),("empty3","scan"),("batch","scan"),
                             ("join8","bank_rows"),("half","short_groups"),("oldtop","scan"),
                             ("serial","left_B"),("four","backing_B")):
            bad = deepcopy(j[-1])
            bad[method][field] = str(int(bad[method][field])+10000001)
            with self.assertRaises(ValueError):
                validate(j[1],bad)

    def test_counts(self):
        jobs = jobs_for(offline=True)
        counts = {(r["case"],r["phase"],r["method"]):r for r in read(ROOT/"arm/counts.csv")}
        self.assertEqual(verify(jobs,counts),756)
        c = next(iter(jobs))
        for phase,name,field in (("full","four","insns"),("full","bridge","stores"),
                                 ("full","oldtop","work_read_B"),("full","save8","insns"),
                                 ("full","serial","allocated_B"),("full","half","work_write_B"),
                                 ("full","empty3","dst_write_B"),("setup","join8","dst_read_B"),
                                 ("setup","old3","dst_write_B"),("setup","batch","allocated_B"),
                                 ("setup","top","allocated_B")):
            record = counts[c,phase,name]
            old = record[field]
            record[field] = int(old)+1
            with self.assertRaises(ValueError):
                verify(jobs,counts)
            record[field] = old


if __name__=="__main__":
    unittest.main()
