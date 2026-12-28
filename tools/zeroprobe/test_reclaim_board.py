"""Check live-slot accounting and the predeclared two-reader comparison."""
import unittest

from test_ribbon_board import check_registration
from analyze import FOCUS
from reclaim_report import evaluate, summarize
from reuse import RECLAIM_TOTALS
from row_reclaim_arm import NAMES, ROOT, jobs_for, read, verify


class ReclaimBoard(unittest.TestCase):
    def test_registration(self):
        check_registration(self,"reclaim",53,22,14,NAMES,RECLAIM_TOTALS)

    def test_plans(self):
        jobs = jobs_for(offline=True)
        self.assertEqual(sum(int(j[1]["writes"]) for j in jobs.values()),1211)
        self.assertEqual(sum(int(j[1]["hint"])-int(j[1]["remainder"]) for j in jobs.values()),122075)
        counts = {(r["case"],r["phase"],r["method"]):r for r in read(ROOT/"arm/counts.csv")}
        self.assertEqual(verify(jobs,counts),798)
        case = next(c for c,j in jobs.items() if int(j[1]["writes"]))
        for name,phase,k in (("four","setup","allocated_B"),("half","full","insns"),
                             ("reuse4","full","work_read_B"),("top4","full","work_write_B"),
                             ("top3","full","insns"),("old4top","full","insns"),
                             ("pack-old","setup","allocated_B"),("pack-reuse","full","read_B"),
                             ("pack-reuse","setup","dst_write_B"),("fast-half","full","taken")):
            r = counts[case,phase,name]
            old = r[k]
            r[k] = int(old)+1
            with self.assertRaises(ValueError):
                verify(jobs,counts)
            r[k] = old

    def test_two_ratios(self):
        jobs = jobs_for(offline=True)
        cases = [j[1] for j in jobs.values()]
        plans = read(ROOT/"plans.csv")
        times,pairs = [],[]
        for c,job in jobs.items():
            for name in NAMES:
                n = {"old3":10,"four":20,"reuse3":2,"reuse4":6}.get(name,9)
                d = int(job[8]["four"]["base"])
                times.append(dict(case=c,method=name,ns1=n,ns2=2*n,work_B=8*(129+d)))
            for pair in FOCUS["reclaim"].split():
                a,b = pair.split("/")
                pairs.append(dict(case=c,method=a,reference=b,result="held",speed1="1",speed2="1"))
        groups,detail,bands = evaluate(cases,times,plans,2)
        self.assertEqual(list(map(len,groups.values())),[27,15])
        self.assertEqual((len(detail),len(bands)),(84,4))
        for row in bands:
            self.assertEqual(row["relative1"],"1.500000" if row["mode"]=="plain" else "1.000000")
            self.assertEqual(row["relative1"],row["relative2"])
            self.assertEqual(row["saved"],122075 if row["band"]=="writes" else 0)
        groups2 = summarize(groups,pairs,pairs,2)
        self.assertEqual(len(groups2),88)
        self.assertTrue(all(g["held"]==g["n"] for g in groups2))
        with self.assertRaises(ValueError):
            summarize(groups,pairs+pairs[:1],pairs,2)
        for bad in (0,"NaN","Infinity"):
            next(r for r in times if r["method"]=="top3")["ns1"] = bad
            with self.assertRaises(ValueError):
                evaluate(cases,times,plans,2)


if __name__=="__main__":
    unittest.main()
