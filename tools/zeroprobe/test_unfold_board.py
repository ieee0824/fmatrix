"""Check fitted reader controls and conditional long-tail accounting."""
import unittest

from test_ribbon_board import check_registration
from reuse import UNFOLD_TOTALS
from row_unfold_arm import CONTRASTS, NAMES, ROOT, jobs_for, local_law, read, verify
from unfold_report import evaluate
import search_envelope as host


class UnfoldBoard(unittest.TestCase):
    def test_registration(self):
        check_registration(self,"unfold",54,24,20,NAMES,UNFOLD_TOTALS)
        self.assertEqual(host.sources("unfold"),host.sources("ribbon"))
        for name in NAMES:
            for mode in ("ready","quick","sized"):
                self.assertEqual(host.search(name,mode),"" if mode=="ready" or name in host.LOCAL else mode)

    def test_reserve_and_counts(self):
        local_law()
        jobs = jobs_for(offline=True)
        counts = {(r["case"],r["phase"],r["method"]):r for r in read(ROOT/"arm/counts.csv")}
        self.assertEqual(verify(jobs,counts),840)
        c = next(c for c,j in jobs.items() if int(j[6]["round"]["wide"]))
        for name,phase,k in (("bank","setup","allocated_B"),("pad","full","insns"),
                             ("round","full","work_read_B"),("one","full","work_write_B"),
                             ("price","setup","dst_write_B"),("pad3","full","left_B"),
                             ("reed","full","read_B"),("expand","full","dst_read_B")):
            r = counts[c,phase,name]
            old = r[k]
            r[k] = int(old)+1
            with self.assertRaises(ValueError):
                verify(jobs,counts)
            r[k] = old

    def test_contrast(self):
        cases,plans = read(ROOT/"cases.csv"),read(ROOT/"plans.csv")
        references = {(r["case"],r["method"]):r for r in read(ROOT/"arm/counts.csv") if r["phase"]=="full"}
        times,pairs = [],[]
        for p in plans:
            name,c = p["method"],p["case"]
            x = references[c,name]
            wide = int(p["wide"]) if name in ("pad","round") else 0
            times.append(dict(case=c,method=name,insns=x["insns"],left_B=x["left_B"],
                              cycles1=999999-8*wide,cycles2=999999+4*wide,miss1=0,miss2=1,dep1=2,dep2=3))
        for r in cases:
            for a,b in CONTRASTS:
                pairs.append(dict(case=r["case"],method=a,reference=b,group="focus",result="held"))
        detail,rows = evaluate(cases,plans,times,pairs,2)
        self.assertEqual((len(detail),len(rows)),(84,8))
        for r in rows:
            self.assertEqual(r["n"],r["held"])
            if r["active"]:
                self.assertEqual((r["per_row_cycles1"],r["median_cycles2"]),("8.000000","-4.000000"))
                self.assertEqual(r["wide"],17752 if r["band"]=="all" else 4103)
            else:
                self.assertEqual(r["per_row_cycles1"],"")
        row = next(x for x in times if x["method"]=="pad7")
        for k,bad in (("insns",1),("left_B",0),("cycles1",0),("miss1","NaN")):
            old = row[k]
            row[k] = bad
            with self.assertRaises(ValueError):
                evaluate(cases,plans,times,pairs,2)
            row[k] = old


if __name__=="__main__":
    unittest.main()
