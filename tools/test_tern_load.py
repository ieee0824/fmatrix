import unittest

from tern_load import combine, compare, eligibility
from tern_product import flag


def point(wall=100, pre=100, post=100, cpu=None, reps=1):
    row = dict(pre_ns=pre, post_ns=post, probe_reps=reps, wall_ns=wall,
               cpu_ns=wall if cpu is None else cpu, thread_ns=wall, reps=1, per_rep=1)
    row["flags"] = flag(row,100)
    row["flag"] = any(row["flags"])
    return row


class FilterTests(unittest.TestCase):
    def test_rates(self):
        self.assertEqual(eligibility([point(120,110,100),point(140,200,220,reps=2)]),(True,True))
        self.assertEqual(eligibility([point(100,89,100)]),(True,False))
        self.assertEqual(eligibility([point(100,150,151),point(122,150,152)]),(False,True))
        self.assertEqual(eligibility([point(cpu=94)]),(False,False))

    def test_joint(self):
        data = {}
        for i in range(4):
            for side in range(2):
                data[i,side] = dict(x=point(), a=point(101 + 21*side), b=point(122 - 19*side))
        # The faster comparator changes in the reversed pass.
        v = compare(data,4,"x",("a","b"))
        self.assertEqual(v["both"],4)
        self.assertAlmostEqual(v["raw"][0],(1.01*1.03)**0.5)
        for name in data[0,0]:
            for side in range(2):
                data[0,side][name] = point(120,140,140)
        data[1,0]["b"]=point(122,85,90)
        data[2,1]["a"]=point(122,100,151)
        v=compare(data,4,"x",("a","b"))
        for k in ("both","local_only","series_only","excluded"):
            self.assertEqual(v[k],1)
        detail,summary=combine({("mul","trial",1,"x","best8"):[v,v]})
        self.assertEqual(detail[0]["common_result"],"insufficient")
        self.assertEqual([r["usable"] for r in summary],[1,1,0])
        self.assertEqual(detail[0]["local_result"],"held")
        self.assertEqual(detail[0]["series_result"],"held")

    def test_reversal(self):
        row=dict(raw=(1.2,1.2,1.2),series=(1.2,1.2,1.2),local=(1.2,1.2,0.93),
                 common=(),both=1,local_only=2,series_only=1,excluded=4)
        detail,_=combine({("mul","trial",1,"a","b"):[row,row]})
        self.assertEqual(detail[0]["local_result"],"held")
        self.assertEqual(detail[0]["series_result"],"faster")


if __name__=="__main__":
    unittest.main()
