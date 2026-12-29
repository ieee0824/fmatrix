import unittest
from collections import Counter

from tern_burst import PAIRS, ROSTER, SCHEDULE, audit, methods, score, window_kind


class Burst(unittest.TestCase):
    def test_boundaries(self):
        record=dict(kind="finite",start="15",end="43")
        self.assertEqual([window_kind(record,u) for u in (14,15,43,44)],
                         ["before","inside","inside","after"])
        self.assertEqual(window_kind(dict(kind="unbounded",start="3",end=""),3000),"inside")
        self.assertEqual(window_kind(dict(kind="empty"),4),"never")
        self.assertEqual(window_kind(dict(kind="insufficient"),4),"unavailable")

    def test_roster(self):
        self.assertEqual(Counter(n for _,n,_ in ROSTER.values()),{1:24,2:46})
        self.assertEqual(methods(128,1),("s30",("dense","pinned","row8")))
        self.assertEqual(methods(1024,1)[1][1],"vec8")
        self.assertEqual(methods(1024,2)[1][1],"tile8")
        self.assertEqual(len(SCHEDULE),8)

    def test_pairwise_drop(self):
        def sample(t):
            return dict(wall_ns=t,thread_ns=t,cpu_ns=t,flag=False,reps=1,per_rep=1)
        group={(i,j):{"a":sample(100),"b":sample(200),"c":sample(110)}
               for i in range(PAIRS) for j in (0,1)}
        for i in range(6):
            group[i,1]["c"]["flag"]=True
            group[i,1]["c"]["wall_ns"]=10
        n,t=score(group,"a",("b","c"))
        self.assertEqual(n,PAIRS-6)
        self.assertEqual(t["all","wall_ns"],0.6)
        self.assertEqual(t["clean","wall_ns"],1.1)
        self.assertEqual(t["all","cpu_ns"],1.1)
        group[0,0]["c"]["flag"]=True
        self.assertEqual(score(group,"a",("b","c"))[0],n)

    def test_incomplete(self):
        with self.assertRaises(ValueError):
            audit([],1,{})


if __name__=="__main__":
    unittest.main()
