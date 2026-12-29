import unittest
from fractions import Fraction

from calibrate import distance, predict, prices, ratio


class Calibration(unittest.TestCase):
    def test_geometry(self):
        for m in (1,2,17,4096):
            for n in (1,12,76):
                for k in (3,157,914520):
                    for l in (4,1178):
                        x,y=(m,k),(n,l)
                        self.assertEqual(distance(x,y),distance(y,x))
                        self.assertEqual(distance(x,y),max(ratio(k,l),ratio(m*m*l,n*n*k)))
                        self.assertEqual(distance(x,y)==1,x==y)

    def test_tie_by_first_anchor(self):
        rows=[((8,80),Fraction(x)) for x in [160,80,800,40,160,320,160]]
        self.assertEqual(predict((8,80),rows)["near1"],160)
        self.assertEqual(predict((8,80),rows[::-1])["near3"],160)
        self.assertEqual(predict((8,80),rows[1:]+rows[:1])["near1"],80)

    def test_known_cpi(self):
        rows=[((m,m*19),Fraction(m*57)) for m in range(1,8)]
        s=predict((17,21),rows)
        self.assertEqual(s["count"],21)
        self.assertEqual(set(v for k,v in s.items() if k!="count"),{63})
        with self.assertRaises(ValueError):
            predict((17,21),rows[:2])

    def test_does_not_read_target(self):
        anchors=[str(m) for m in range(1,8)]
        cases=anchors+["new"]
        plans={c:{"a":(4,100),"b":(10,80)} for c in cases}
        cycles={(c,n):Fraction(x) for c in anchors for n,x in [("a",110),("b",175)]}
        a=prices(cases,plans,anchors,cycles)
        cycles.update({("new","b"):1,("new","a"):99999})
        self.assertEqual(a,prices(cases,plans,anchors,cycles))
        self.assertEqual(a["new","a"]["near1"],110)
        self.assertEqual(a["new","b"]["near1"],175)


if __name__=="__main__":
    unittest.main()
