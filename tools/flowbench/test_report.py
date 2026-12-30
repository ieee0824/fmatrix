"""Independent roster checks for both short product experiments."""
import unittest

from report import BLAS, audit, design, fixtures


class Protocol(unittest.TestCase):
    def test_rosters(self):
        for fragile, jobs, n, comparisons in ((False, 10, 18, 8640), (True, 7, 13, 4368)):
            s, methods = design(fragile)
            shapes = fixtures(fragile)
            rows = [dict(case=name, group=g, m=str(m), k=str(k), n=str(width), method=method,
                         cap="0", batch=str(method in BLAS).lower())
                    for name, (g, m, k, width) in shapes.items() for method in sorted(methods)]
            roster = s.roster(audit(rows, shapes, methods), "product")
            self.assertEqual(len(roster), jobs)
            self.assertEqual(sum(len(x)*48 for x in roster.values()), comparisons)
            for actual in roster.values():
                self.assertEqual(len(actual), n)
                self.assertTrue({s.anchor, "duplicate", "dense", "blas", "blas32"} <= actual)
            for subjects, controls in s.groups.values():
                self.assertLessEqual(subjects, s.compare)
                self.assertLessEqual(controls, methods)
                for target in subjects:
                    self.assertTrue(controls - {target})
            for bad in (rows[:-1], rows + rows[:1], [dict(rows[0], n="2")] + rows[1:],
                        [dict(rows[0], batch="missing")] + rows[1:]):
                with self.assertRaises(ValueError):
                    audit(bad, shapes, methods)


if __name__ == "__main__":
    unittest.main()
