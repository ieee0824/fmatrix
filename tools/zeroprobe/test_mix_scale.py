"""Cross-check the price interval on small exact problems, without validation times."""
from fractions import Fraction as Q
import random
import unittest

from mix_scale import Event, calibrate, choices, evaluate, freeze, interior, measured


class PriceInterval(unittest.TestCase):
    def test_tied_threshold(self):
        # An exact switch could win on both if two tie breakers disagree.
        # No open interval avoids both losses.
        a = Event(Q(3,5), Q(4), Q(1))
        b = Event(Q(3,5), Q(1), Q(2))
        self.assertEqual(calibrate([b,a]), (Q(2), Q(0), Q(3,5), (a,b)))
        self.assertEqual(calibrate([a,b]), (Q(2), Q(0), Q(3,5), (a,b)))
        self.assertEqual(interior(Q(0),Q(3,5)),Q(1,2))

    def test_edges(self):
        self.assertEqual(interior(Q(0),None),Q(1))
        self.assertEqual(interior(Q(10**12),None),10**12+1)
        self.assertEqual(interior(Q(0),Q(1,10**12)),Q(1,10**12+1))
        self.assertEqual(interior(Q(1446,1999),Q(10957,14879)),Q(8,11))
        for events in ([], [Event(Q(0),Q(1),Q(1))], [Event(Q(1),Q(1,2),Q(1))]):
            with self.assertRaises(ValueError):
                calibrate(events)
        for a,b in ((2,2),(3,1),(-1,2)):
            with self.assertRaises(ValueError):
                interior(Q(a),Q(b))

    def test_against_every_interval(self):
        rng = random.Random(280012)
        for _ in range(600):
            events = [Event(Q(rng.randint(1,12),rng.randint(1,12)),
                            Q(rng.randint(5,18),5),Q(rng.randint(7,18),7))
                      for _ in range(rng.randint(1,16))]
            bound,lo,hi,(i,j) = calibrate(events)
            self.assertLessEqual(i.cross,j.cross)
            self.assertEqual(min(i.other_loss,j.mix_loss),bound)
            t = sorted({e.cross for e in events})
            outside = t[-1]+1
            edges = [Q(0),*t,outside]
            def worst(x):
                return max(e.mix_loss if x<e.cross else e.other_loss for e in events)
            direct = {((a+b)/2):worst((a+b)/2) for a,b in zip(edges,edges[1:])}
            self.assertEqual(bound,min(direct.values()))
            for x,w in direct.items():
                self.assertEqual(w==bound,lo<x and (hi is None or x<hi))
            price = interior(lo,hi)
            self.assertGreater(price,lo)
            if hi is not None:
                self.assertLess(price,hi)
                for d in range(1,price.denominator):
                    self.assertGreaterEqual(Q(int(d*lo)+1,d),hi)
            self.assertEqual(worst(price),bound)

    def test_frozen(self):
        price, grids = freeze(True)
        self.assertEqual(price,Q(8,11))
        self.assertEqual(len(grids["book"]),26*8)
        self.assertEqual(len(grids["hold"]),30*8)
        # Synthetic equal times also exercise the held-out roster.
        for name,grid in grids.items():
            equal = {(x.case,k):Q(1) for x in grid for k in x.allowed}
            pairs,scores = evaluate(choices(name),{"same":equal},price)
            self.assertEqual(len(pairs),len(grid))
            self.assertTrue(all(r["best"]==r["within"]==r["n"] for r in scores))
        _,scores = evaluate(grids["book"],measured("book"),price)
        for r in scores:
            if (r["scope"],r["limit"],r["rule"]) == ("all","named","after"):
                self.assertEqual(r["within"],r["n"])


if __name__=="__main__":
    unittest.main()
