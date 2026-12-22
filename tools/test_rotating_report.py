import unittest
from rotating_report import check


class RotatingTest(unittest.TestCase):
    def test_indivisible_pool(self):
        base = dict(case="step:32@8", rights=8, cycles=10, reps=80,
                    method="one", fp_exact="true", max_abs=0., max_scaled=0.)
        check([base, dict(base, method="prepare-one", reps=10)])
        for bad in (dict(reps=79), dict(case="step:32@4"), dict(fp_exact="false"),
                    dict(max_abs=.1), dict(method="prepare-state")):
            with self.assertRaises(ValueError):
                check([dict(base, **bad)])


if __name__ == "__main__":
    unittest.main()
