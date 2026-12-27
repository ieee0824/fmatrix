"""Check bit lifts against exact integer diagonal reduction on small systems."""
from itertools import product
from random import Random
import unittest

from row_address_rank import bounds, make_layout, rank16
from row_address_splits import MOD, _diagonal, observation_matrix


class LookupRanks(unittest.TestCase):
    def check_input(self,sizes,obs):
        cols = [bytes(col) for col in zip(*obs,strict=True)]
        a = observation_matrix(sizes,obs)
        diagonal,_ = _diagonal(a)
        rows,known,d = bounds(cols,sizes)
        expected = sum(x%MOD!=0 for x in diagonal)
        self.assertEqual(d["rank2"],sum(x%2!=0 for x in diagonal))
        self.assertLessEqual(expected,d["upper"])
        for basis in (known,{}):
            n,orders = rank16(rows,sum(sizes),basis)
            self.assertEqual(n,expected)
            self.assertEqual(len(orders),n-d["rank2"])
        if d["rank2"]==expected:
            self.assertEqual(len(make_layout(cols,sizes,expected)),64)
        return orders

    def test_binary(self):
        opts = list(product(range(2),repeat=3))
        for mask in range(1,1<<8):
            rows = [x for i,x in enumerate(opts) if mask>>i&1]
            if all(len(set(col))==2 for col in zip(*rows)):
                self.check_input([2]*3,rows)

    def test_random(self):
        rng = Random(20261228)
        for _ in range(180):
            sizes = [rng.randrange(1,5) for _ in range(rng.randrange(1,8))]
            n = rng.randrange(max(sizes),40)
            cols = []
            for q in sizes:
                col = list(range(q))+[rng.randrange(q) for _ in range(n-q)]
                rng.shuffle(col)
                cols.append(col)
            self.check_input(sizes,list(zip(*cols,strict=True)))

    def test_lift_boundaries(self):
        for depth in (1,2,3,7,13,14,15,16,17):
            obs = [(0,0,0,0),(0,0,0,1)]
            for i in range(1,depth+1):
                obs.extend(((i,i,0,0),(i,0,i,0),(i+1 if i<depth else 0,i,i,0)))
            self.assertEqual(self.check_input([depth+1]*3+[2],obs),[depth] if depth<16 else [])

    def test_multiple_orders(self):
        rng = Random(1777)
        obs = [(0,0,0,0),(0,0,0,1)]
        offset = 0
        for width in (6,1,15,2,16):
            for i in range(offset+1,offset+width+1):
                obs.extend(((i,i,0,0),(i,0,i,0),(i+1 if i<offset+width else 0,i,i,0)))
            offset += width
        for _ in range(3):
            rng.shuffle(obs)
            self.assertEqual(self.check_input([offset+1]*3+[2],obs),[1,2,6,15])


if __name__=="__main__":
    unittest.main()
