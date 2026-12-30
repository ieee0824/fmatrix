"""Regression checks for pooling pairs across temporally separated visits."""
import unittest
from tern_revisit import PASSES, PAIRS, blocks, by_visit, changes


class Temporal(unittest.TestCase):
    def test_schedule(self):
        self.assertEqual([x for n in range(3) for x in blocks(n)],list(range(4,22)))

    @staticmethod
    def series():
        def sample(n):
            return dict(wall_ns=n,cpu_ns=n,thread_ns=n,per_rep=1,reps=1,pre_ns=100,
                        post_ns=100,probe_reps=1,flag=False,flags=(False,False,False))
        return [{(j,d):{"a":sample(10),"b":sample(20)} for j in range(PAIRS) for d in (0,1)}
                for _ in range(PASSES)]

    def test_single_visit_does_not_qualify(self):
        history = self.series()
        for visit in history[1:]:
            for j in range(PAIRS):
                visit[j,0]["b"].update(flag=True,flags=(False,False,True))
        observed,v = by_visit(history,"a","b")
        self.assertEqual(v["good"],PAIRS)
        self.assertEqual(v["series_visits"],1)
        self.assertEqual(observed["series"],())
        self.assertEqual(observed["common"],())
        self.assertEqual(observed["local"],(2.,)*3)
        history[-1][0,0]["b"].update(flag=False,flags=(False,False,False))
        observed,v = by_visit(history,"a","b")
        self.assertEqual(v["good"],PAIRS+1)
        self.assertEqual(v["series_visits"],2)
        self.assertEqual((v["first_visits"],v["spread_visits"]),(1,2))
        self.assertEqual(observed["series"],(2.,)*3)
        self.assertEqual(observed["common"],(2.,)*3)
        with self.assertRaises(ValueError):
            by_visit(history[1:],"a","b")

    def test_bad_local_control_and_clock(self):
        history = self.series()
        history[1][0,1]["a"].update(pre_ns=75)
        history[2][1,0]["b"].update(flag=True,flags=(True,False,False))
        r,v = by_visit(history,"a","b")
        self.assertEqual((r["both"],r["series_only"],r["local_only"],r["excluded"]),
                         (PASSES*PAIRS-2,1,0,1))
        self.assertEqual(v["series_visits"],PASSES)

    def test_same_inputs_are_required(self):
        row = dict(case="one",method="x",reference="y",series="1",raw="2",series_result="held")
        self.assertEqual(list(changes([row],[row]))[0]["decision_after"],"held")
        with self.assertRaises(ValueError):
            list(changes([row],[dict(row,case="two")]))


if __name__=="__main__":
    unittest.main()
