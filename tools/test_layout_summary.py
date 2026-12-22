import unittest

from layout_summary import choose, evaluate, matched
from layout_windows import DENSE, TEST


def block(latencies):
    g = {}
    for i in range(6):
        for d in range(2):
            g[i, d] = {}
            for m in TEST+DENSE:
                t = latencies.get(m, 500)
                g[i, d][m] = dict(wall_ns=t, cpu_ns=t, thread_ns=t, reps=1,
                                  pre_ns=100, post_ns=100, probe_reps=1)
    return g


class LayoutTest(unittest.TestCase):
    def test_out_of_sample(self):
        a = block(dict(prefix=1, tile=100, blas=2, **{"gemm-64": 150}))
        b = block(dict(prefix=100, tile=25, blas=160, **{"gemm-64": 50}))
        blocks = [a, a, b, b]
        self.assertEqual([choose(blocks, DENSE, w) for w in range(4)],
                         ["gemm-64", "gemm-64", "blas", "blas"])
        row, holds = list(evaluate("fake", blocks))[2]
        self.assertEqual(row["method"], "int4")
        self.assertEqual(row["choices"], "tile tile prefix prefix")
        self.assertEqual(row["controls"], "gemm-64 gemm-64 blas blas")
        self.assertEqual([r["speed"] for r in holds], [1.5, 1.5, 1.6, 1.6])
        self.assertAlmostEqual(row["speed"], 1.55)
        self.assertEqual(row["pairs"], 24)
        self.assertEqual(row["stable"], 24)
        self.assertNotIn("input_bytes", row)
        self.assertNotEqual(row["full_speed"], row["speed"])

    def test_probe_population(self):
        a = block(dict(prefix=10, tile=20, blas=20))
        for methods in a.values():
            for name in ("prefix", "blas"):
                methods[name].update(pre_ns=30, post_ns=30)
        r = matched([a], ["prefix"], ["blas"])
        self.assertEqual(r["clean"], 6)
        self.assertEqual(r["stable"], 0)
        self.assertEqual(r["speed"], 2)
        a[4, 1]["blas"]["post_ns"] = 100
        r = matched([a], ["prefix"], ["blas"])
        self.assertEqual(r["clean"], 5)

    def test_ties_and_errors(self):
        g = block({})
        self.assertEqual(choose([g]*4, ("gemm-64", "blas"), 2), "gemm-64")
        with self.assertRaises(ValueError):
            matched([g], ["blas"], ["blas"])
        with self.assertRaises(ValueError):
            matched([g]*2, ["tile"], ["blas"])


if __name__ == "__main__":
    unittest.main()
