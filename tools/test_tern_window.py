import unittest
from fractions import Fraction
from itertools import product

from tern_window import CLOCKS, ROW_ONLY, elapsed_fraction, solve, summarize, window


class Windows(unittest.TestCase):
    def test_strict_endpoints(self):
        self.assertEqual(solve([(-6,2,"a"),(14,-2,"b")]),("finite",4,6,"a","b"))
        self.assertEqual(solve([(-5,2,"a"),(13,-2,"b")])[:3],("finite",3,6))
        self.assertEqual(solve([(0,0,"ref")])[0],"empty")
        self.assertEqual(solve([(1,0,"ref")])[:3],("unbounded",1,None))
        self.assertEqual(solve([(-1,1,"a"),(2,-1,"b")])[0],"empty")
        self.assertEqual(elapsed_fraction(dict(wall_ns=100,reps=3,per_rep=4),"wall_ns"),Fraction(25,3))

    def test_brute_force(self):
        for a,b,c,d in product(range(-4,5),repeat=4):
            x,y=Fraction(a,3),Fraction(d,2)
            kind,lo,hi,*_=solve([(x,b,1),(c,y,2)])
            found=[i for i in range(1,16) if x+b*i>0 and c+y*i>0]
            self.assertEqual(kind=="empty",not found)
            got=[] if lo is None else list(range(lo,(hi if hi is not None else 15)+1))
            self.assertEqual(found,got)

    def test_control_switch(self):
        def obs(values):
            return (4,{(q,k):values for q in ("all","clean") for k in CLOCKS})
        refs=("dense","vec8","row8")
        prep=[obs((10,100,80,6))]
        mul=[obs((20,15,19,24))]
        # Strict inequalities are 210 < 60N and 120N < 1790.
        r=window(prep,mul,refs,ROW_ONLY)
        self.assertEqual(r[:3],("finite",4,14))
        self.assertTrue(r[3].startswith("row8/"))
        self.assertTrue(r[4].startswith("dense/"))
        self.assertEqual(window(prep,mul,refs,0)[:3],("finite",2,14))
        self.assertEqual(window(prep,mul,refs,1)[0],"empty")
        mul.append(obs((20,15,19,24)))
        mul[1][1]["clean","thread_ns"]=(20,10,19,24)
        self.assertEqual(window(prep,mul,refs,ROW_ONLY)[:3],("finite",4,8))
        del mul[1][1]["all","thread_ns"]
        self.assertEqual(window(prep,mul,refs,ROW_ONLY)[0],"insufficient")

    def test_counts_include_closed_boundaries(self):
        row=dict(n=2,method="x",reference="y",free=0)
        res,=summarize([dict(row,kind="finite",start=2,end=4),
                        dict(row,kind="unbounded",start=4,end=None),
                        dict(row,kind="empty",start=None,end=None)])
        self.assertEqual([res["at_"+str(i)] for i in (1,2,4,8)],[0,1,2,1])


if __name__=="__main__":
    unittest.main()
