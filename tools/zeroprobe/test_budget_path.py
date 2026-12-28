from fractions import Fraction
import unittest

from budget_path import evaluate, SCOPES


class BudgetPath(unittest.TestCase):
    def test_first_feasible_level_and_price_reversal(self):
        names = SCOPES["gray"]["all"]
        panels = [dict(case=c,m=10,band=b) for c,b in (("a","spoken"),("b","middle"))]
        plans = []
        t = {}
        for c in ("a","b"):
            for j,n in enumerate(names):
                left = (300 if c=="a" else 320) if j==0 else (320 if j==1 else 640)
                plans.append(dict(case=c,method=n,left_B=left,work_B=1024,kernel=2 if j==0 else 1))
                t[c,n] = Fraction(1000000 * (1 if j==0 else 2))
        rows = evaluate("gray",panels,plans,{"s":(t,{})})
        self.assertEqual(len(rows),18)
        data = {(r["left_per_row"],r["kind"]):r for r in rows if r["cap_B"]==2048}
        self.assertEqual(data[30,"synthetic"]["n"],0)
        self.assertEqual(data[30,"public"]["chosen_ms"],"1.000000")
        q = data[32,"all"]
        self.assertEqual((q["chosen_ms"],q["oracle_ms"]),("4.000000","2.000000"))
        self.assertEqual((q["prev_n"],q["slower_5"],q["faster_5"]),(1,1,0))
        self.assertEqual(data[0,"all"]["prev_n"],2)
        self.assertEqual(data[0,"all"]["slower_5"],0)


if __name__ == "__main__":
    unittest.main()
