"""No live clocks. Exercise equality, short-lived wins and mixed host assignments."""
import unittest

from recipe_cost import band_times, contains, host_costs, interval, model, ns, scaled, wins


class Cost(unittest.TestCase):
    def test_integer_intersection(self):
        for x in range(-31,32):
            for y in range(-8,9):
                result = interval(x,y)
                for n in range(1,40):
                    self.assertEqual(contains(result,n),x+y*n>0)

    def test_strict_boundaries(self):
        self.assertEqual(wins((9,1,20),(0,20,19),0),(1,9))
        self.assertEqual(wins((1,1,20),(0,2,21),5),None)
        self.assertEqual(wins((1,2,10),(0,1,11),5),(5,None))
        self.assertEqual(wins((1,2,10),(1,2,10),0),None)
        self.assertEqual(wins((0,3,2),(0,1,3),0),(3,None))
        self.assertEqual(wins((0,3,2),(0,4,2),0),(1,None))

    def test_foreign_clocks(self):
        row = dict(setup_us1="9",setup_us2="5",stable_ns1="400",stable_ns2="500",valid1="16",valid2="12")
        cost = {("a","hybrid"):(10,20),("a","center"):(8,9),("a","all"):(18,28)}
        self.assertEqual(model("a","narrow",row,2,cost,"one",True),(20,scaled("9000"),scaled("500")))
        self.assertEqual(model("a","index",row,2,cost,"all",False),(0,scaled("5000"),scaled("400")))
        self.assertEqual(model("a","early",row,2,cost,"ready",True)[0],0)
        self.assertEqual(model("a","early",row,2,cost,"one",False)[0],8)
        self.assertEqual(model("a","early",row,2,cost,"all",True)[0],28)
        with self.assertRaises(ValueError):
            band_times(dict(row,valid2="0"),2,True)
        with self.assertRaises(ValueError):
            band_times(row,1,False)
        self.assertEqual(ns(scaled("0.125678",True)),"125.678000")
        self.assertEqual(len(host_costs()),210)


if __name__=="__main__":
    unittest.main()
