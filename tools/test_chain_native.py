import unittest

import chain_native as cn
import chain_native_report as report


def sample(wall=1000, pre=1000, post=1000):
    return dict(wall_ns=wall, cpu_ns=wall, thread_ns=wall, pre_ns=pre, post_ns=post,
                probe_reps=4, reps=1, products=1, left_B=8, work_B=16, groups=7)


class Native(unittest.TestCase):
    def test_thresholds(self):
        self.assertTrue(report.admissible([sample(post=1100),sample() | {"thread_ns":950}],5,10))
        self.assertFalse(report.admissible([sample(post=1101)],5,10))
        self.assertFalse(report.admissible([sample() | {"thread_ns":949}],5,10))
        self.assertFalse(report.admissible([sample() | {"cpu_ns":1051}],5,10))
        self.assertFalse(report.admissible([sample(1000, 1110, 1110),sample()],5,10))
        self.assertTrue(report.admissible([sample(),sample(1000, 1040, 1050)],2,5))

    def test_pair_and_window(self):
        blocks = [{(i,d):{"new":sample(4000 if d else 1000),"old":sample(3000)}
                   for i in range(cn.PAIRS) for d in (0,1)} for _ in range(cn.WINDOWS)]
        r = report.measure(blocks,"new","old")
        self.assertEqual(float(r["speed"]),1.5)
        self.assertEqual(float(r["forward"]),3)
        self.assertEqual(float(r["reverse"]),0.75)
        self.assertEqual((r["enough"],r["passed"]),(1,24))
        for pair in range(cn.PAIRS):
            blocks[0][pair,0]["old"]["cpu_ns"]=50
        r = report.measure(blocks,"new","old")
        self.assertEqual((r["enough"],r["passed"]),(0,18))
        self.assertEqual(float(r["speed"]),1.5)

    def test_independent_seeds(self):
        jobs=[job for mode in cn.ALL_MODES for job in cn.schedule(mode)]
        self.assertEqual(len(jobs), 480+38*4+50*4)
        self.assertEqual(len(set(job["order_seed"] for job in jobs)),len(jobs))
        for mode in cn.ALL_MODES:
            for w in range(cn.WINDOWS):
                self.assertEqual({j["case"] for j in jobs if j["mode"]==mode and j["window"]==w},
                                 set(cn.archive(mode)))

    def test_confirm_cases_and_controls(self):
        before, after = cn.archive(), cn.archive("confirm")
        self.assertEqual(len(after.keys() - before.keys()), 14)
        for name in before:
            for method, original in before[name].items():
                for k in ("inputs", "answer", "retained_B", "work_B"):
                    self.assertEqual(original[k], after[name][method][k])
        for mode in cn.ALL_MODES:
            compared = {t for pair in report.references(mode) for t in pair}
            self.assertEqual(compared, set(cn.methods(mode)))

    def test_policy_measures_time_loss(self):
        common = dict(suite="x",method="zip-four",reference="local-chain",
                      enough=0,stable="NA")
        rows = [dict(**common,case="a",speed="0.8"),dict(**common,case="b",speed="1.2")]
        plan = [dict(case="a",choice="zip-four"),dict(case="b",choice="local-chain")]
        a,b = report.zip_policy(rows,plan)
        self.assertEqual((a["faster"],b["faster"]),(0,0))
        self.assertAlmostEqual(float(a["overhead_pct"]),25)
        self.assertAlmostEqual(float(b["overhead_pct"]),20)
        self.assertEqual((a["stable_choice_speed"],b["stable_choice_speed"]),("NA","NA"))
