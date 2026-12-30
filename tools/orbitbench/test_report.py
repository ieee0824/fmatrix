"""Run directly with python3 -B tools/orbitbench/test_report.py."""
import unittest

from metadata import BLAS, audit, expected, matrices, methods
from report import STUDY


class Protocol(unittest.TestCase):
    def test_rosters(self):
        shapes = matrices()
        self.assertEqual(sum(len(methods(n, m)) for n, m in shapes.items()), 1124)
        for phase in ("product", "setup"):
            rows = []
            for (name, width), group in expected(phase).items():
                cat, family, m, k, _ = shapes[name]
                self.assertTrue({STUDY.anchor, "duplicate", "path"} <= group)
                self.assertEqual("blas" in group, cat != "basis")
                self.assertEqual("blas32" in group, cat not in ("basis", "parity"))
                self.assertEqual("known" in group, "-g4-" in name)
                self.assertEqual("exact" in group, k <= 256)
                for method in group - {"duplicate"}:
                    rows.append(dict(case=name, group=family, m=m, k=k, n=width, method=method,
                                     batch=str(width > 0 and method in BLAS).lower(),
                                     cap=0 if width else min(128, max(1, 131072//(m*k)))))
            audit(rows, phase)
            with self.assertRaises(ValueError):
                audit(rows[1:], phase)
            with self.assertRaises((KeyError, ValueError)):
                audit(rows + [rows[0]], phase)

    def test_strict_reuse(self):
        def times(name, x):
            return dict(case="c", method=name, n=1, wall1=x, wall2=x, wall_stable1=x, wall_stable2=x,
                        guard1=1, window1=1, kept1=8, guard2=1, window2=1, kept2=8)
        p = dict(case="c", group="x", m=10, k=4, n=1, method="unit", reference="dense", result="faster")
        st = times("unit", 90)
        data = dict(product_times=[times("unit", 10), times("dense", 20)], product_paired=[p],
                    setup_times=[st], setup_paired=[])
        read = lambda: next(STUDY.recovery(data))
        self.assertEqual(read()["repeat"], 10)  # after 9 calls the times are equal
        st["wall_stable2"] = 121
        self.assertEqual(read()["repeat"], 13)
        st["window2"] = 0
        self.assertIsNone(read()["repeat"])
        st["window2"] = 1
        p["result"] = "held"
        self.assertIsNone(read()["repeat"])
        p["result"] = "faster"
        p["reference"] = "blas"
        data["product_times"][1] = times("blas", 15)
        data["setup_times"].append(times("blas", 140))
        setup_pair = dict(case="c", method="unit", reference="blas", kept1=9, kept2=6)
        data["setup_paired"] = [setup_pair]
        self.assertEqual(read()["repeat"], 1)
        setup_pair["kept2"] = 5
        self.assertIsNone(read()["repeat"])


if __name__ == "__main__":
    unittest.main()
