"""Regression checks on the projected-signal constraints, using exact arithmetic."""
import unittest
from itertools import product

from trit_bitplane import directions, legal_rows, mod128, rank2, test as exclusion
from trit_lookup_rank import POINTS, analyze, basis, index, possible, projected_rank
from trit_review_28 import CUBE, dot, weights


class ProjectedSignalTests(unittest.TestCase):
    def test_elimination(self):
        self.assertEqual(len(basis([])),0)
        self.assertEqual(len(basis([(1,2,3),(3,6,9),(0,0,0)])),1)
        self.assertEqual(len(basis([(0,0,2),(0,3,7),(1,2,3)])),3)
        self.assertEqual(len(basis([(0,2,3),(3,1,1),(6,6,8)])),2)
        self.assertEqual(rank2([(0,1,0),(0,3,0),(1,2,4)]),2)

    def test_kernel(self):
        types=list(weights())
        self.assertEqual(len(types),25)
        for p in types:
            # Choose any four independent signed differences over F2.
            self.assertEqual(rank2(directions(p)),4)
            self.assertLessEqual(legal_rows(p),mod128(p))
        counts=exclusion((1,3,9,28,84))
        self.assertGreater(counts["bit6"],0)
        self.assertEqual(counts["biases"], counts["bit7"]+counts["bit6"])

    def test_table(self):
        self.assertEqual(len(POINTS),243)
        self.assertEqual(index(-1,2,True,False),64)
        self.assertEqual(index(-2,2,True,True),0)
        self.assertEqual(index(-3,2,True,True),255)
        self.assertEqual(index(127,8,True,False),0)
        self.assertEqual(index(-128,8,True,False),1)
        p=(1,3,9,28,84)
        ids=[index(dot(p,x),2,True,False) for x in CUBE]
        self.assertEqual(possible(ids,48),((),0))
        self.assertEqual(possible(ids,64),((3,4),2))
        self.assertEqual(projected_rank(p,(3,4)),(3,3))
        self.assertEqual(projected_rank(p,(4,)),(2,4))
        # An affine table with no support on the first three digits.
        for a,b in product((1,13,-2),repeat=2):
            tab={64:0}
            for ix,x in zip(ids,CUBE):
                target=a*x[3]+b*x[4]
                self.assertEqual(tab.setdefault(ix,target),target)
        old=[index(dot(p,x),2,False,False) for x in CUBE]
        self.assertFalse(possible(old,64)[0])

    def test_full_scan(self):
        cnt,a=analyze(48)
        self.assertEqual((cnt["constant"],a),(4672,[]))
        cnt,b=analyze(64)
        self.assertEqual((cnt["settings"],cnt["rank"],len(b)),(4672,66,6))
        self.assertEqual({x[0] for x in b},{(1,3,9,28,84)})
        self.assertEqual({x[1] for x in b},set(range(-3,3)))


if __name__=="__main__":
    unittest.main()
