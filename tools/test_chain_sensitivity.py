import unittest

import chain_sensitivity as cs


class Sensitivity(unittest.TestCase):
    def test_symmetric_multiplicative_load(self):
        def obs(t,p):
            return dict(wall_ns=t,pre_ns=p,post_ns=p,reps=2,products=1,probe_reps=10)
        block = {(0,0):dict(new=obs(4,2),old=obs(6,1)),
                 (0,1):dict(new=obs(2,1),old=obs(12,2))}
        raw, relative = cs.one_window(block,"new","old")
        self.assertAlmostEqual(raw[0],3)
        self.assertAlmostEqual(relative[0],3)
        block[0,1]["new"] = obs(8,4)
        raw, relative = cs.one_window(block,"new","old")
        self.assertAlmostEqual(raw[0],1.5)
        self.assertAlmostEqual(relative[0],3)

    def test_omit_round_or_case(self):
        x = [[1],[1],[2],[5]]
        y = [[2],[2],[3],[6]]
        got = cs.row("s","new","old",[(x,x),(y,y)])
        self.assertEqual(float(got["speed"]),2)
        self.assertEqual(float(got["min_omit_window"]),1.5)
        self.assertEqual(float(got["max_omit_window"]),2.5)
        self.assertEqual(float(got["min_omit_case"]),1.5)
        self.assertEqual(float(got["max_omit_case"]),2.5)
