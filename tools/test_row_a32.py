"""Offline regression checks for the instruction-cost checkpoint."""
import unittest

from row_a32_plan import OLD, MODES, ROOT, actual, check, read, solve
from row_a32_price import dispatch, table
from row_hot_cover import reverse_greedy
from row_hot_gap import bounds, prices


class A32Price(unittest.TestCase):
    def test_rows_and_tables(self):
        self.assertEqual([dispatch(g) for g in range(1,17)],
                         [2,4,6,8,10,12,12,27,3,5,7,9,11,13,13,25])
        self.assertEqual([table(w,1) for w in (8,9,16,17,24,25,128)],
                         [523,955,955,1385,1385,1834,7042])

    def test_more_events_can_cost_less(self):
        # The nearest retained word to 31 is 511. Dropping five bits to
        # get zero is farther but costs three fewer instructions.
        words = [31]+([i<<9 for i in range(255)]+[511])*8
        plans = solve(words)
        for name,p,n in (("ham-all",0,4),("sign-all",5,0)):
            part, = plans[name]["parts"]
            self.assertEqual((part["positive"],part["negative"]),(p,n))
        self.assertEqual(plans["ham-all"]["fee"]-plans["sign-all"]["fee"],3)

    def test_unobserved_budget(self):
        freq = dict.fromkeys((0,3,13,14),1)
        fees,_ = prices(freq)
        self.assertEqual(bounds(freq,fees,2),(4,2,3,3,4,2,2))
        self.assertEqual(reverse_greedy(freq,2)[1],4)

    def test_frozen_traces(self):
        rows = read(ROOT/"cases.csv")
        plans = {(p["case"],p["method"]):p for p in read(ROOT/"plans.csv")}
        counts = {(p["case"],p["method"]):p for p in read(ROOT/"arm/counts.csv") if p["phase"]=="full"}
        self.assertEqual((len(rows),len(plans),len(counts)),(36,288,324))
        for r in rows:
            c = r["case"]
            group = {m:plans[c,m] for m in OLD+MODES}
            check(r,group)
            for name,p in group.items():
                value = counts[c,name]
                self.assertEqual(int(value["insns"]),274+actual(r,p),(c,name))
                self.assertEqual(int(value["allocated_B"]),0)


if __name__=="__main__":
    unittest.main()
