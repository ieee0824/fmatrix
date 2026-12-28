import unittest
from trit_fallback import check, inner_equalities
from trit_lookup_rank import index, projected_rank
from trit_review_28 import CUBE, dot


class FallbackTest(unittest.TestCase):
    def test_in_range_pairs_only(self):
        self.assertEqual(len(list(inner_equalities([0,0]+[64]*241,64))),1)

    def test_all(self):
        expected = {16:(1460,2920,292,0,0),
                    32:(1752,2628,292,0,0),
                    48:(1898,2336,330,108,0),
                    64:(2044,2336,260,0,32)}
        found = check()
        self.assertEqual(found.keys(),expected.keys())
        for slots,c in found.items():
            self.assertEqual(tuple(c[k] for k in ("fixed","size","constant","span","tied")),
                             expected[slots])
            self.assertEqual(sum(c.values()),4672)

    def test_six_tables(self):
        p = (1,3,9,28,84)
        self.assertEqual(projected_rank(p,(3,)),(3,4))
        self.assertEqual(projected_rank(p,(4,)),(2,4))
        for b in range(-3,3):
            table = {}
            for x in CUBE:
                i = index(dot(x,p)+b,2,int(b in (-1,0)),False)
                target = 16*(x[3]+3*x[4])
                if i >= 64:
                    self.assertEqual(target,0)
                else:
                    self.assertEqual(table.setdefault(i,target),target)


if __name__=="__main__":
    unittest.main()
