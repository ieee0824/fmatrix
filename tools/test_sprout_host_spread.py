import unittest
from fractions import Fraction

from sprout_host_spread import interval, relation


class Stress(unittest.TestCase):
    def test_exact(self):
        self.assertEqual(interval([{"t":"5","reps":"3"},{"t":"8","reps":"3"}],"t"),
                         (Fraction(5,3),Fraction(13,6),Fraction(8,3)))
        def spans(x,y):
            return {"cpu":(x,x,x),"wall":(y,y,y)}
        self.assertEqual(relation(spans(20,20),spans(21,22)),"overlap")
        self.assertEqual(relation(spans(20,20),spans(22,21)),"overlap")
        self.assertEqual(relation(spans(20,20),spans(22,22)),"faster")
        self.assertEqual(relation(spans(22,22),spans(20,20)),"slower")
        self.assertEqual(relation(spans(22,20),spans(20,22)),"overlap")


if __name__=="__main__":
    unittest.main()
